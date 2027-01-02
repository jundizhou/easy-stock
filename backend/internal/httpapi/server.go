package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/appsettings"
	"easy-stock/backend/internal/cockpit"
	"easy-stock/backend/internal/foundation"
	"easy-stock/backend/internal/marketemotion"
	"easy-stock/backend/internal/methodology"
	"easy-stock/backend/internal/monitor"
	"easy-stock/backend/internal/notification"
	"easy-stock/backend/internal/portfolioinspection"
	"easy-stock/backend/internal/portfoliooptimization"
	"easy-stock/backend/internal/providers/cls"
	"easy-stock/backend/internal/providers/duanxianxia"
	"easy-stock/backend/internal/providers/eastmoney"
	"easy-stock/backend/internal/providers/fund"
	futurespositionprovider "easy-stock/backend/internal/providers/futuresposition"
	"easy-stock/backend/internal/providers/hotstock"
	marketoverviewprovider "easy-stock/backend/internal/providers/marketoverview"
	"easy-stock/backend/internal/providers/sina"
	"easy-stock/backend/internal/providers/tdx"
	"easy-stock/backend/internal/providers/tencent"
	"easy-stock/backend/internal/resonance"
	"easy-stock/backend/internal/review"
	"easy-stock/backend/internal/runtimelog"
	"easy-stock/backend/internal/sector"
	"easy-stock/backend/internal/sectorflowsample"
	"easy-stock/backend/internal/stockanalysis"
	"easy-stock/backend/internal/strategy/inflection"
	"easy-stock/backend/internal/themeindex"
	"easy-stock/backend/internal/themelibrary"
)

type Server struct {
	portfolioFX              portfolioFXRates
	monitor                  *monitor.Engine
	monitorStore             *monitor.Store
	monitorPreferences       *monitor.PreferencesStore
	monitorNotifications     *notification.Dispatcher
	stockSuggest             SymbolSuggester
	etfDirectionMarket       ETFDirectionMarketProvider
	etfUnderlyingFinancials  StockFinancialSupplementProvider
	etfUnderlyingValuation   StockValuationProvider
	etfExecution             ETFExecutionProvider
	etfProvider              ETFProvider
	etfKLinePrimary          RawKLineProvider
	etfKLineFallback         RawKLineProvider
	ladderThemeAI            *ladderThemeAI
	cockpit                  *cockpit.Service
	cockpitLive              cockpitLiveFacts
	mux                      *http.ServeMux
	token                    string
	realtimeProvider         RealtimeProvider
	kLinePrimary             KLineProvider
	kLineFallback            KLineProvider
	marketKLine              KLineProvider
	hongKongFinancials       HongKongFinancialProvider
	newsProvider             NewsProvider
	stockNewsSearch          StockNewsSearchProvider
	sectorMap                SectorMapProvider
	themeOverview            ThemeOverviewProvider
	themeIndex               *themeindex.Service
	limitUpProvider          LimitUpProvider
	marketPools              MarketPoolProvider
	stockConcepts            StockConceptProvider
	stockValuation           StockValuationProvider
	stockBusiness            StockBusinessProfileProvider
	stockFinancialSupplement StockFinancialSupplementProvider
	stockDirectory           StockDirectoryProvider
	industryStocks           IndustryStocksProvider
	hotStockProvider         HotStockProvider
	futuresPosition          FuturesPositionProvider
	marketOverview           MarketOverviewProvider
	etfSubscriptions         ETFSubscriptionProvider
	resonanceMatrix          *resonance.IntradayMatrix
	resonance                *resonance.Service
	// sectorFlowSamples 是板块资金流本地采样库：上游分时接口不可用时，曲线由它拼接。
	sectorFlowSamples        *sectorflowsample.Store
	sectorFlowSampleInterval time.Duration
	inflection               InflectionEvaluator
	themeSnapshots           *themeSnapshotCache
	limitUpSnapshots         *limitUpLadderCache
	limitUpProgress          *shortTermCache[limitUpLadderData]
	emotionProgress          *shortTermCache[marketemotion.History]
	stockDirectories         *stockDirectoryCache
	hotStockRanks            *hotStockRankCache
	marketSnapshots          *marketOverviewCache
	marketEmotion            *marketEmotionEngine
	marketEmotionIntraday    *marketEmotionIntradayCache
	reviewStore              *review.Store
	portfolioStore           *portfolioinspection.Store
	portfolioInspection      *portfolioinspection.Service
	portfolioScheduler       *portfolioinspection.Scheduler
	portfolioOptimization    *portfoliooptimization.Service
	portfolioExpectation     *portfolioinspection.ExpectationService
	stockResearchStore       *stockanalysis.ResearchStore
	stockResearch            *stockanalysis.ResearchService
	reviewImporter           ReviewImporter
	settingsStore            *appsettings.Store
	notificationSender       notificationSender
	notifications            *notification.Dispatcher
	reviewAutomation         *review.Automation
	reviewScheduler          *review.DailyScheduler
	agentGateway             agent.Gateway
	usageGateway             agent.Gateway
	masteryLibrary           *methodology.Library
	marketEmotionStore       *marketemotion.Store
	themeRadarStore          *duanxianxia.Store
	themeLibrary             *themelibrary.Store
	themeLibraryRefreshAt    string
	themeProgress            *themeProgressCache
	startupError             error
	logger                   *log.Logger
	tokenUsage               *tokenUsageStore
	sourceHealth             *sourceHealthCache
}

// eastMoneyDesktopOptions 接入桌面端提供的东财能力：浏览器会话（nid18）与 push2 转发桥。
//
// 分时资金流（push2 fflow/kline）有会话门禁；此外 push2 整条报价链路会按客户端
// 指纹拦截非浏览器请求（Go 直接被断连），所以桌面端把请求交给 Chromium 代发。
// 网页版两项都拿不到，保持直连 + 无会话的降级行为。
func eastMoneyDesktopOptions() []eastmoney.Option {
	var options []eastmoney.Option
	if provider := eastmoney.NewBrowserSessionProviderFromEnv(); provider != nil {
		options = append(options, eastmoney.WithSessionProvider(provider))
	}
	if proxy := eastmoney.NewPush2ProxyFromEnv(); proxy != nil {
		options = append(options, eastmoney.WithPush2Proxy(proxy))
	}
	return options
}

func NewServer(config any) *Server {
	cfg := normalizeConfig(config)
	tokenUsage := newTokenUsageStore(cfg.SettingsPath)
	if cfg.Logger == nil {
		cfg.Logger = log.Default()
	}
	var startupErrors []error
	sinaClient := sina.NewClient()
	eastMoneyClient := eastmoney.NewClient(eastMoneyDesktopOptions()...)
	tencentClient := tencent.NewClient()
	// Split TDX into dedicated interactive vs batch pools so bulk background
	// daily K-line scans (theme index, market emotion) never starve foreground
	// stock/ETF K-line charts or core domestic index quotes.
	tdxInteractiveClient := tdx.NewClient()
	tdxBatchClient := tdx.NewClient()
	adjustedBars := newKLineChain(tdxInteractiveClient, eastMoneyClient)
	batchAdjustedBars := newKLineChain(tdxBatchClient, eastMoneyClient)
	if cfg.ETF == nil {
		cfg.ETF = fund.NewClient()
		if cfg.ETFDirectionMarket == nil {
			cfg.ETFDirectionMarket = eastMoneyClient
		}
		if cfg.ETFUnderlyingFinancials == nil {
			cfg.ETFUnderlyingFinancials = sinaClient
		}
		if cfg.ETFUnderlyingValuation == nil {
			cfg.ETFUnderlyingValuation = tencentClient
		}
		if cfg.ETFExecution == nil {
			cfg.ETFExecution = sinaClient
		}
	}
	if cfg.ETFKLinePrimary == nil {
		cfg.ETFKLinePrimary = newRawKLineChain(tdxInteractiveClient, eastMoneyClient)
	}
	if cfg.ETFKLineFallback == nil {
		cfg.ETFKLineFallback = sinaClient
	}
	clsClient := cls.NewClient()
	if cfg.Realtime == nil {
		if cfg.StockValuation == nil {
			cfg.StockValuation = tencentClient
		}
		cfg.Realtime = realtimeFallback{primary: sinaClient, fallback: tencentClient}
	}
	usingDefaultKLinePrimary := cfg.KLinePrimary == nil
	stockBarSources := []KLineProvider{cfg.KLinePrimary}
	if usingDefaultKLinePrimary {
		stockBarSources = []KLineProvider{tdxInteractiveClient, eastMoneyClient}
		cfg.KLinePrimary = adjustedBars
	}
	if cfg.KLineFallback == nil {
		cfg.KLineFallback = sinaClient
	}
	if cfg.HongKongKLine == nil {
		cfg.HongKongKLine = tencentClient
	}
	if cfg.HongKongFinancials == nil {
		cfg.HongKongFinancials = eastMoneyClient
	}
	if cfg.News == nil {
		if cfg.StockNews == nil {
			cfg.StockNews = eastMoneyClient
		}
		cfg.News = clsClient
	}
	var kaipanlaService *duanxianxia.Service
	if strings.TrimSpace(cfg.ThemeRadarDBPath) != "" {
		if store, err := duanxianxia.OpenStore(cfg.ThemeRadarDBPath); err == nil {
			client := duanxianxia.NewClient(duanxianxia.ClientConfig{BaseURL: cfg.DuanxianxiaBaseURL})
			kaipanlaService = duanxianxia.NewService(client, store, duanxianxia.ServiceConfig{
				RefreshInterval:  5 * time.Minute,
				LeaderThemeLimit: 3,
			})
		} else if cfg.StrictPersistence {
			startupErrors = append(startupErrors, fmt.Errorf("open theme radar database: %w", err))
		}
	}
	usingDefaultLimitUp := cfg.LimitUp == nil
	if usingDefaultLimitUp {
		if kaipanlaService != nil {
			cfg.LimitUp = duanxianxia.NewLimitUpProvider(kaipanlaService, eastMoneyClient)
		} else {
			cfg.LimitUp = eastMoneyClient
		}
	}
	if cfg.MarketPools == nil {
		cfg.MarketPools = eastMoneyClient
	}
	if cfg.StockConcept == nil && usingDefaultLimitUp {
		cfg.StockConcept = eastMoneyClient
	}
	if cfg.StockBusiness == nil {
		cfg.StockBusiness = eastMoneyClient
		if cfg.StockFinancialSupplement == nil {
			cfg.StockFinancialSupplement = sinaClient
		}
	}
	if cfg.StockDirectory == nil {
		cfg.StockDirectory = eastMoneyClient
	}
	if cfg.IndustryStocks == nil {
		cfg.IndustryStocks = tencentClient
	}
	if cfg.ETFSubscriptions == nil {
		cfg.ETFSubscriptions = eastMoneyClient
	}
	if cfg.IntradayTrends == nil {
		// Use a dedicated TDX client for intraday resonance so bulk daily K-line
		// scans (such as theme-index refreshes) cannot starve or cool down intraday slots.
		cfg.IntradayTrends = newIntradayTrendsChain(tdx.NewClient(), eastMoneyClient)
	}
	if cfg.MarketOverview == nil {
		cfg.MarketOverview = marketoverviewprovider.New(eastMoneyClient, tencentClient, tencentClient, sinaClient,
			marketoverviewprovider.WithDomesticIndexes(tdxInteractiveClient),
			marketoverviewprovider.WithSecondaryIndexFallback(sinaClient),
			marketoverviewprovider.WithAnnouncementFallback(sinaClient))
	}
	if cfg.SectorMap == nil {
		mapper := sector.NewMapper(
			eastMoneyClient,
			sector.WithQuoteProvider(sinaClient),
			sector.WithLimitUpProvider(cfg.LimitUp),
			sector.WithStockCatalogProvider(eastMoneyClient),
		)
		var defaultSectorMap SectorMapProvider = mapper
		var defaultThemeOverview ThemeOverviewProvider = mapper
		var radarFallback sector.RadarFallback = mapper
		if cfg.ThemeRadarFallback != nil {
			radarFallback = cfg.ThemeRadarFallback
		}
		var radarSource sector.RadarSnapshotSource
		if kaipanlaService != nil {
			radarSource = kaipanlaService
		}
		radar := sector.NewRadarProvider(radarSource, radarFallback, cfg.Realtime, sector.RadarProviderConfig{
			IndustryMomentum:  cfg.MarketOverview,
			IndustryStocks:    tencentClient,
			FallbackFillLimit: 16,
		})
		defaultSectorMap = radar
		defaultThemeOverview = radar
		cfg.SectorMap = defaultSectorMap
		if cfg.ThemeOverview == nil {
			cfg.ThemeOverview = defaultThemeOverview
		}
	}
	if cfg.Inflection == nil {
		cfg.Inflection = inflection.NewEngine(inflection.DefaultConfig())
	}
	if cfg.ReviewStore == nil {
		store, err := review.OpenStore(cfg.ReviewDBPath)
		if err == nil {
			cfg.ReviewStore = store
		} else if cfg.StrictPersistence {
			startupErrors = append(startupErrors, fmt.Errorf("open review database: %w", err))
			cfg.ReviewStore, _ = review.OpenStore(":memory:")
		} else {
			cfg.ReviewStore, _ = review.OpenStore(":memory:")
		}
	}
	if cfg.MarketEmotionStore == nil {
		store, err := marketemotion.OpenStore(cfg.MarketEmotionDBPath)
		if err == nil {
			cfg.MarketEmotionStore = store
		} else if cfg.StrictPersistence {
			startupErrors = append(startupErrors, fmt.Errorf("open market emotion database: %w", err))
			cfg.MarketEmotionStore, _ = marketemotion.OpenStore("")
		} else {
			cfg.MarketEmotionStore, _ = marketemotion.OpenStore("")
		}
	}
	if cfg.SectorFlowSampleStore == nil && strings.TrimSpace(cfg.SectorFlowSampleDBPath) != "" {
		store, err := sectorflowsample.OpenStore(cfg.SectorFlowSampleDBPath)
		if err == nil {
			cfg.SectorFlowSampleStore = store
		} else {
			// 采样库只用于降级，打不开就退回纯上游模式，不应阻塞启动。
			cfg.Logger.Printf("level=warn event=startup feature=market-data task=sector_flow_sampler error=%q", runtimelog.Redact(err.Error()))
		}
	}
	if cfg.ThemeLibraryStore == nil && strings.TrimSpace(cfg.ThemeLibraryDBPath) != "" {
		store, err := themelibrary.Open(cfg.ThemeLibraryDBPath)
		if err == nil {
			cfg.ThemeLibraryStore = store
		} else {
			cfg.Logger.Printf("level=warn event=startup feature=market-data task=theme_library error=%q", runtimelog.Redact(err.Error()))
		}
	}
	if cfg.PortfolioStore == nil {
		store, err := portfolioinspection.OpenStore(cfg.PortfolioDBPath)
		if err == nil {
			cfg.PortfolioStore = store
		} else if cfg.StrictPersistence {
			startupErrors = append(startupErrors, fmt.Errorf("open portfolio inspection database: %w", err))
			cfg.PortfolioStore, _ = portfolioinspection.OpenStore(":memory:")
		} else {
			cfg.PortfolioStore, _ = portfolioinspection.OpenStore(":memory:")
		}
	}
	if cfg.StockResearchStore == nil {
		store, err := stockanalysis.OpenResearchStore(cfg.StockResearchDBPath)
		if err != nil {
			if cfg.StrictPersistence {
				startupErrors = append(startupErrors, fmt.Errorf("open stock research database: %w", err))
			}
			store, _ = stockanalysis.OpenResearchStore(":memory:")
		}
		cfg.StockResearchStore = store
	}
	if cfg.ReviewHTTP == nil {
		cfg.ReviewHTTP = &http.Client{Timeout: 90 * time.Second}
	}
	if cfg.SettingsStore == nil {
		store, err := appsettings.Open(cfg.SettingsPath)
		if err == nil {
			cfg.SettingsStore = store
		} else if cfg.StrictPersistence {
			startupErrors = append(startupErrors, fmt.Errorf("open settings: %w", err))
			cfg.SettingsStore, _ = appsettings.Open("")
		} else {
			cfg.SettingsStore, _ = appsettings.Open("")
		}
	}
	if cfg.HotStocks == nil {
		cfg.HotStocks = hotstock.NewClient()
	}
	if cfg.FuturesPosition == nil {
		cfg.FuturesPosition = futurespositionprovider.NewClient()
	}
	if cfg.AgentGateway != nil && (!cfg.StrictPersistence || len(startupErrors) == 0) {
		values := cfg.SettingsStore.Snapshot()
		var migratedKey *string
		if strings.TrimSpace(values.LLM.APIKey) != "" {
			key := strings.TrimSpace(values.LLM.APIKey)
			migratedKey = &key
			if updated, err := cfg.SettingsStore.Update(func(next *appsettings.Values) error {
				next.LLM.APIKey = ""
				return nil
			}); err == nil {
				values = updated
			}
		}
		if profileGateway, ok := cfg.AgentGateway.(agent.ProfileGateway); ok {
			if migratedKey == nil {
				if key, err := cfg.AgentGateway.ModelAPIKey(); err == nil && strings.TrimSpace(key) != "" {
					migratedKey = &key
				}
			}
			_ = profileGateway.SyncLLMProfile(values.LLM, values.ActiveLLMProfileID, migratedKey)
		} else {
			_ = cfg.AgentGateway.SyncLLM(values.LLM, migratedKey)
		}
	}
	usageGateway := newTokenUsageGateway(cfg.AgentGateway, tokenUsage)
	if service, ok := cfg.AgentGateway.(*agent.Service); ok {
		service.RestoreSelection(cfg.SettingsStore.Snapshot().AgentRuntime)
	}
	if cfg.ReviewImporter == nil {
		cfg.ReviewImporter = review.NewImporter(cfg.ReviewHTTP)
	}
	if cfg.ReviewAutomation == nil {
		cfg.ReviewAutomation = review.NewAutomation(cfg.ReviewStore, cfg.ReviewImporter, cfg.SettingsStore, cfg.ReviewHTTP, usageGateway)
	}
	if dailyMarketProvider := newReviewDailyMarketProvider(cfg.MarketOverview); dailyMarketProvider != nil {
		cfg.ReviewAutomation.SetDailyMarketProvider(dailyMarketProvider)
	}
	aStockBars := newKLineChain(append(stockBarSources, cfg.KLineFallback)...)
	s := &Server{
		stockSuggest:            eastMoneyClient,
		sourceHealth:            newSourceHealthCache(cfg.DuanxianxiaBaseURL, eastMoneyClient, sinaClient, tencentClient, clsClient, aStockBars),
		etfUnderlyingFinancials: cfg.ETFUnderlyingFinancials, etfUnderlyingValuation: cfg.ETFUnderlyingValuation,
		etfDirectionMarket: cfg.ETFDirectionMarket, etfExecution: cfg.ETFExecution, etfProvider: cfg.ETF, etfKLinePrimary: cfg.ETFKLinePrimary, etfKLineFallback: cfg.ETFKLineFallback,
		mux:                      http.NewServeMux(),
		token:                    cfg.Token,
		realtimeProvider:         cfg.Realtime,
		kLinePrimary:             cfg.KLinePrimary,
		kLineFallback:            cfg.KLineFallback,
		marketKLine:              newMarketKLineChain(cfg.HongKongKLine, aStockBars),
		hongKongFinancials:       cfg.HongKongFinancials,
		newsProvider:             cfg.News,
		stockNewsSearch:          cfg.StockNews,
		sectorMap:                cfg.SectorMap,
		themeOverview:            cfg.ThemeOverview,
		limitUpProvider:          cfg.LimitUp,
		marketPools:              cfg.MarketPools,
		stockConcepts:            cfg.StockConcept,
		stockBusiness:            cfg.StockBusiness,
		stockValuation:           cfg.StockValuation,
		stockFinancialSupplement: cfg.StockFinancialSupplement,
		stockDirectory:           cfg.StockDirectory,
		industryStocks:           cfg.IndustryStocks,
		hotStockProvider:         cfg.HotStocks,
		futuresPosition:          cfg.FuturesPosition,
		marketOverview:           cfg.MarketOverview,
		etfSubscriptions:         cfg.ETFSubscriptions,
		sectorFlowSamples:        cfg.SectorFlowSampleStore,
		sectorFlowSampleInterval: cfg.SectorFlowSampleInterval,
		inflection:               cfg.Inflection,
		themeSnapshots:           newThemeSnapshotCache(30 * time.Second),
		themeProgress:            newThemeProgressCache(),
		limitUpSnapshots:         newLimitUpLadderCache(30 * time.Second),
		limitUpProgress:          &shortTermCache[limitUpLadderData]{},
		emotionProgress:          &shortTermCache[marketemotion.History]{},
		stockDirectories:         newStockDirectoryCache(6 * time.Hour),
		hotStockRanks:            newHotStockRankCache(2 * time.Minute),
		marketSnapshots:          newMarketOverviewCache(45 * time.Second),
		marketEmotionIntraday:    newMarketEmotionIntradayCache(marketEmotionIntradayTTL),
		reviewStore:              cfg.ReviewStore,
		portfolioStore:           cfg.PortfolioStore,
		stockResearchStore:       cfg.StockResearchStore,
		reviewImporter:           cfg.ReviewImporter,
		settingsStore:            cfg.SettingsStore,
		notificationSender:       notification.NewSender(),
		ladderThemeAI:            newLadderThemeAI(cfg.SettingsPath),
		reviewAutomation:         cfg.ReviewAutomation,
		agentGateway:             cfg.AgentGateway,
		usageGateway:             usageGateway,
		masteryLibrary:           cfg.MasteryLibrary,
		marketEmotionStore:       cfg.MarketEmotionStore,
		themeLibrary:             cfg.ThemeLibraryStore,
		themeLibraryRefreshAt:    cfg.ThemeLibraryRefreshAt,
		startupError:             errors.Join(startupErrors...),
		logger:                   cfg.Logger,
		tokenUsage:               tokenUsage,
	}
	if kaipanlaService != nil {
		s.themeRadarStore = kaipanlaService.Store()
		if payload, err := s.themeRadarStore.LoadOverview(context.Background()); err == nil && len(payload) > 0 {
			var cached foundation.ThemeProgress
			if json.Unmarshal(payload, &cached) == nil {
				cached.Refreshing = false
				cached.Meta.Stale = true
				s.themeProgress.value = cached
			}
		}
	}
	if s.themeRadarStore != nil {
		if payload, err := s.themeRadarStore.LoadLadder(context.Background()); err == nil && len(payload) > 0 {
			var cached shortTermProgress[limitUpLadderData]
			if json.Unmarshal(payload, &cached) == nil && cached.Data != nil {
				cached.Refreshing, cached.Stale = false, true
				cached.Data.Meta.Stale = true
				if cached.Data.Intraday != nil {
					cached.Data.Intraday.Stale = true
				}
				s.limitUpProgress.value = cached
			}
		}
	}
	emotionKLinePrimary := s.kLinePrimary
	if usingDefaultKLinePrimary {
		emotionKLinePrimary = batchAdjustedBars
	}
	s.marketEmotion = newMarketEmotionEngine(
		cfg.MarketEmotionStore,
		s.limitUpProvider,
		s.marketPools,
		emotionKLinePrimary,
		s.kLineFallback,
		s.stockConcepts,
	)
	s.notifications = notification.NewDispatcher(func(ctx context.Context, channel string, cfg appsettings.NotificationChannel, message notification.Message) error {
		return s.notificationSender.Send(ctx, channel, cfg, message)
	}, func() appsettings.Notifications { return s.settingsStore.Snapshot().Notifications }, cfg.Logger)
	if cfg.OnLocalNotification != nil {
		s.notifications.SetLocalObserver(cfg.OnLocalNotification)
	}
	monitorStore := cfg.MonitorStore
	var monitorStoreErr error
	if monitorStore == nil {
		monitorStore, monitorStoreErr = monitor.OpenStore(strings.TrimSpace(cfg.MonitorDBPath))
	}
	if monitorStoreErr != nil {
		if cfg.StrictPersistence {
			startupErrors = append(startupErrors, fmt.Errorf("open monitor database: %w", monitorStoreErr))
		}
		monitorStore, _ = monitor.OpenStore("")
	}
	s.monitorPreferences, monitorStoreErr = monitor.OpenPreferences(monitorStore)
	s.monitorStore = monitorStore
	if monitorStoreErr != nil {
		startupErrors = append(startupErrors, fmt.Errorf("open monitor preferences: %w", monitorStoreErr))
	}
	s.monitorNotifications = notification.NewDispatcher(func(ctx context.Context, channel string, cfg appsettings.NotificationChannel, message notification.Message) error {
		return s.notificationSender.Send(ctx, channel, cfg, message)
	}, func() appsettings.Notifications {
		values := s.settingsStore.Snapshot().Notifications
		if s.monitorPreferences == nil || !s.monitorPreferences.Snapshot().NotifyEnabled {
			values.Feishu.Enabled, values.Dingtalk.Enabled = false, false
		}
		return values
	}, cfg.Logger)
	if cfg.OnLocalNotification != nil {
		s.monitorNotifications.SetLocalObserver(cfg.OnLocalNotification)
	}
	notifier := func(ctx context.Context, event monitor.Event) (string, error) {
		return s.NotifyMonitorAlert(ctx, event)
	}
	// 全市场快照按顺序取：东财 clist 为主，新浪全市场列表兜底。
	// 单主源时 push2 一被网络拦掉，监控页就永久降级到持仓范围，
	// 异动名单会一直空着——看起来像"数据逻辑有问题"，其实是没扫到市场。
	snapshotProviders := make([]monitor.SnapshotProvider, 0, 2)
	if cfg.MonitorSnapshot != nil {
		snapshotProviders = append(snapshotProviders, cfg.MonitorSnapshot)
	} else {
		snapshotProviders = append(snapshotProviders, eastMoneyClient)
	}
	snapshotProviders = append(snapshotProviders, sinaClient)
	cfg.MonitorSnapshot = newMonitorSnapshotChain(snapshotProviders...)
	// 板块监控数据源：行情总览服务实现了完整板块能力时才注入，
	// 自定义部署缺能力时对应维度安静沉默（engine 侧有 nil 防御）。
	var sectorRank monitor.SectorRankProvider
	if flow, ok := s.marketOverview.(SectorFlowProvider); ok {
		sectorRank = flow
	}
	s.resonanceMatrix = resonance.NewIntradayMatrix()
	s.monitor = monitor.NewEngine(monitor.EngineConfig{
		Store:    monitorStore,
		Realtime: cfg.Realtime,
		Snapshot: cfg.MonitorSnapshot,
		// 监控中心的日线请求必须和个股分析走同一套市场分流：A 股主备链
		// 不覆盖港股，纯 A 股链会让自选/持仓里的港股拿不到任何日线。
		KLine:              s.marketKLine,
		Index:              cfg.MarketOverview,
		Inspection:         monitorInspectionSource{server: s},
		InspectionHoldings: monitorInspectionSource{server: s},
		SectorRank:         sectorRank,
		SectorIntraday:     monitorSectorIntradaySource{server: s},
		SectorCatalog:      cfg.StockDirectory,
		ThemeCatalog:       monitorThemeSource{server: s},
		Settings: func() monitor.Settings {
			if s.monitorPreferences == nil {
				return monitor.DefaultSettings()
			}
			return s.monitorPreferences.Snapshot().Settings
		},
		Notify:     notifier,
		CanNotify:  s.monitorCanNotify,
		OnSnapshot: s.resonanceMatrix.RecordSnapshot,
		Logger:     cfg.Logger,
	})
	dailyResonanceBars := s.marketKLine
	if usingDefaultKLinePrimary {
		dailyResonanceBars = newKLineChain(tdxBatchClient, eastMoneyClient, sinaClient)
	}
	s.resonance = resonance.NewService(resonance.ServiceConfig{
		Intraday:   cfg.IntradayTrends,
		DailyKLine: dailyResonanceBars,
		Quotes:     cfg.Realtime,
		Matrix:     s.resonanceMatrix,
		Snapshot:   s.monitor,
		Catalog:    cfg.StockDirectory,
		Themes:     resonanceThemeSource{store: s.themeLibrary},
	})
	s.startupError = errors.Join(startupErrors...)
	s.stockResearch = stockanalysis.NewResearchServiceWithPreparation(cfg.StockResearchStore, s.runStockResearch, s.prepareStockResearch, s.notifyStockResearch)
	s.portfolioInspection = portfolioinspection.NewService(cfg.PortfolioStore, usageGateway, s.analyzeStock, cfg.Logger, s.analyzeHoldingResearch)
	s.portfolioInspection.ConfigureCompletion(s.notifyPortfolioInspection)
	s.portfolioInspection.ConfigureResearch(s.resolvePortfolioResearch, s.refreshPortfolioQuotes)
	s.portfolioScheduler = portfolioinspection.NewScheduler(cfg.PortfolioStore, s.portfolioInspection)
	if cfg.ReviewCalendar == nil {
		cfg.ReviewCalendar = review.NewExchangeCalendar(cfg.ReviewStore, cfg.ReviewHTTP)
	}
	s.reviewScheduler = review.NewDailyScheduler(cfg.ReviewStore, s.reviewAutomation, cfg.ReviewCalendar)
	s.reviewAutomation.SetDailySummaryCompleted(s.notifyDailySummary)
	s.portfolioOptimization = portfoliooptimization.NewService(cfg.PortfolioStore, usageGateway, portfoliooptimization.Dependencies{Collect: s.collectOptimizationUniverse, Research: s.resolvePortfolioResearch, Quotes: s.refreshOptimizationQuotes})
	s.portfolioExpectation = portfolioinspection.NewExpectationService(cfg.PortfolioStore, cfg.ReviewStore, usageGateway, s.analyzeStock, cfg.Logger, s.analyzeHoldingResearch)
	s.themeIndex = cfg.ThemeIndex
	if s.themeIndex == nil {
		themeBars := adjustedBars
		if usingDefaultKLinePrimary {
			themeBars = batchAdjustedBars
		}
		history := &themeIndexHistory{primary: adjustedDailyBars{themeBars}, fallback: tencentClient}
		s.themeIndex = themeindex.New(themeindex.Config{
			Boards: eastMoneyClient,
			Resolve: func(ctx context.Context, theme, snapshot string) (foundation.ThemeIndexTarget, error) {
				if resolver, ok := s.sectorMap.(interface {
					ResolveThemeIndex(context.Context, string, string) (foundation.ThemeIndexTarget, error)
				}); ok {
					return resolver.ResolveThemeIndex(ctx, theme, snapshot)
				}
				value, err := s.loadThemeIndexMembers(ctx, theme, snapshot)
				return foundation.ThemeIndexTarget{Name: value.Name, Names: []string{value.Name}}, err
			},
			Members: s.loadThemeIndexMembers,
			KLines:  history.load,
		})
	}
	s.cockpit = s.newCockpitPatrolService(cfg.SettingsPath, cfg.Logger)
	s.routes()
	return s
}

func (s *Server) StartupError() error {
	if s == nil {
		return errors.New("server is nil")
	}
	return s.startupError
}

func (s *Server) Close() error {
	if s != nil && s.themeProgress != nil {
		s.themeProgress.close()
	}
	if s == nil {
		return nil
	}
	if s.limitUpProgress != nil {
		s.limitUpProgress.close()
	}
	if s.emotionProgress != nil {
		s.emotionProgress.close()
	}
	if s.reviewScheduler != nil {
		s.reviewScheduler.Close()
	}
	if s.portfolioScheduler != nil {
		s.portfolioScheduler.Close()
	}
	var closeErrors []error
	if s.monitorNotifications != nil {
		s.monitorNotifications.Close()
	}
	if s.monitorStore != nil {
		closeErrors = append(closeErrors, s.monitorStore.Close())
	}
	if s.notifications != nil {
		s.notifications.Close()
	}
	if s.portfolioOptimization != nil {
		s.portfolioOptimization.Close()
	}
	if s.portfolioInspection != nil {
		s.portfolioInspection.Close()
	}
	if s.stockResearch != nil {
		s.stockResearch.Close()
	}
	if s.stockResearchStore != nil {
		closeErrors = append(closeErrors, s.stockResearchStore.Close())
	}
	if s.reviewStore != nil {
		closeErrors = append(closeErrors, s.reviewStore.Close())
	}
	if s.marketEmotionStore != nil {
		closeErrors = append(closeErrors, s.marketEmotionStore.Close())
	}
	if s.sectorFlowSamples != nil {
		closeErrors = append(closeErrors, s.sectorFlowSamples.Close())
	}
	if s.portfolioStore != nil {
		closeErrors = append(closeErrors, s.portfolioStore.Close())
	}
	if s.themeRadarStore != nil {
		closeErrors = append(closeErrors, s.themeRadarStore.Close())
	}
	if s.themeLibrary != nil {
		closeErrors = append(closeErrors, s.themeLibrary.Close())
	}
	return errors.Join(closeErrors...)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	startedAt := time.Now()
	requestID := runtimeRequestID(r)
	loggedWriter := &requestLogWriter{ResponseWriter: w}
	loggedWriter.Header().Set("X-Request-ID", requestID)
	defer s.logRequest(r, loggedWriter, requestID, startedAt)

	s.withCORS(loggedWriter, r)
	if r.Method == http.MethodOptions {
		if !s.allowedBrowserOrigin(r.Header.Get("Origin")) {
			writeError(loggedWriter, http.StatusForbidden, "不允许跨站页面访问本机接口")
			return
		}
		loggedWriter.WriteHeader(http.StatusNoContent)
		return
	}
	if !s.authorized(r) {
		writeError(loggedWriter, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.allowedBrowserOrigin(r.Header.Get("Origin")) {
		writeError(loggedWriter, http.StatusForbidden, "不允许跨站页面访问本机接口")
		return
	}
	s.mux.ServeHTTP(loggedWriter, r)
}

func (s *Server) RunReviewScheduler(ctx context.Context) {
	if s.reviewAutomation != nil {
		s.logSchedulerLifecycle(ctx, "reviews", "subscription_sync", func() {
			s.reviewAutomation.RunScheduler(ctx, s.logger)
		})
	}
}

func (s *Server) RunMarketEmotionScheduler(ctx context.Context) {
	if s.marketEmotion != nil {
		s.logSchedulerLifecycle(ctx, "short-term", "market_emotion", func() {
			s.marketEmotion.runScheduler(ctx, s.logger)
		})
	}
}

// RunSectorFlowSampler 常驻记录板块资金流快照，让分时资金/价格曲线在上游
// 分钟序列接口不可用时仍能从本地采样拼接出来。
func (s *Server) RunSectorFlowSampler(ctx context.Context) {
	provider, ok := s.marketOverview.(SectorFlowProvider)
	if !ok || s.sectorFlowSamples == nil {
		return
	}
	interval := s.sectorFlowSampleInterval
	if interval <= 0 {
		interval = sectorflowsample.DefaultInterval
	}
	sampler := sectorflowsample.NewSampler(s.sectorFlowSamples, provider, sectorflowsample.SamplerConfig{
		Interval: interval,
		Logger:   s.logger,
	})
	sampler.Run(ctx)
}

func (s *Server) RunMasteryScheduler(ctx context.Context) {
	if s.masteryLibrary == nil {
		return
	}
	if s.logger != nil {
		s.logger.Printf("level=info event=scheduler_start feature=trading-mastery task=mastery_snapshot")
		defer s.logger.Printf("level=info event=scheduler_stop feature=trading-mastery task=mastery_snapshot")
	}
	s.refreshMasterySnapshot(ctx, false)
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.refreshMasterySnapshot(ctx, true)
		}
	}
}

func (s *Server) logSchedulerLifecycle(_ context.Context, feature, task string, run func()) {
	if s.logger != nil {
		s.logger.Printf("level=info event=scheduler_start feature=%s task=%s", feature, task)
		defer s.logger.Printf("level=info event=scheduler_stop feature=%s task=%s", feature, task)
	}
	run()
}

func (s *Server) refreshMasterySnapshot(ctx context.Context, force bool) {
	startedAt := time.Now()
	_, err := s.masteryLibrary.Snapshot(ctx, force)
	if s.logger == nil {
		return
	}
	if err != nil {
		s.logger.Printf("level=warn event=scheduler_error feature=trading-mastery task=mastery_snapshot force=%t duration_ms=%d error=%q", force, time.Since(startedAt).Milliseconds(), runtimelog.Redact(err.Error()))
		return
	}
	s.logger.Printf("level=info event=scheduler_run feature=trading-mastery task=mastery_snapshot force=%t duration_ms=%d", force, time.Since(startedAt).Milliseconds())
}

// RunSingleJob executes a single bounded background task on demand (for mobile
// WorkManager / AlarmManager triggers without keeping 24/7 goroutine loops).
func (s *Server) RunSingleJob(ctx context.Context, jobName string) error {
	switch strings.ToLower(strings.TrimSpace(jobName)) {
	case "mastery-refresh":
		if s.masteryLibrary == nil {
			return nil
		}
		_, err := s.masteryLibrary.Snapshot(ctx, true)
		return err
	case "review-sync":
		if s.reviewAutomation == nil {
			return nil
		}
		_ = s.reviewAutomation.SyncAll(ctx)
		return nil
	case "market-emotion":
		if s.marketEmotion == nil {
			return nil
		}
		_, err := s.marketEmotion.load(ctx)
		return err
	case "theme-library":
		if s.themeLibrary == nil {
			return nil
		}
		s.refreshThemeLibrary(ctx)
		return nil
	default:
		return fmt.Errorf("未知的定时任务: %s", jobName)
	}
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("GET /api/v1/sources", s.sources)
	s.mux.HandleFunc("GET /api/v1/quotes/realtime", s.realtime)
	s.mux.HandleFunc("GET /api/v1/quotes/kline", s.kline)
	s.mux.HandleFunc("GET /api/v1/quotes/kline/batch", s.klineBatch)
	s.mux.HandleFunc("GET /api/v1/market/news", s.news)
	s.mux.HandleFunc("GET /api/v1/market/indexes", s.marketIndexesHandler)
	s.mux.HandleFunc("GET /api/v1/market/national-team-etfs/subscriptions", s.etfSubscriptionsHandler)
	s.mux.HandleFunc("GET /api/v1/market/index-series", s.marketIndexSeriesHandler)
	s.mux.HandleFunc("GET /api/v1/market/industries", s.marketIndustriesHandler)
	s.mux.HandleFunc("GET /api/v1/market/flows", s.marketFlowsHandler)
	s.mux.HandleFunc("GET /api/v1/market/sector-flows", s.marketSectorFlowsHandler)
	s.mux.HandleFunc("GET /api/v1/market/sector-flow-intraday", s.marketSectorFlowIntradayHandler)
	s.mux.HandleFunc("GET /api/v1/market/sector-price-intraday", s.marketSectorPriceIntradayHandler)
	s.mux.HandleFunc("GET /api/v1/market/resonance/compare", s.marketResonanceCompareHandler)
	s.mux.HandleFunc("GET /api/v1/market/resonance/scan", s.marketResonanceScanHandler)
	s.mux.HandleFunc("GET /api/v1/market/resonance/status", s.marketResonanceStatusHandler)
	s.mux.HandleFunc("GET /api/v1/market/resonance/daily/compare", s.marketDailyResonanceCompareHandler)
	s.mux.HandleFunc("GET /api/v1/market/resonance/daily/scan", s.marketDailyResonanceScanHandler)
	s.mux.HandleFunc("GET /api/v1/market/theme-library", s.themeLibraryListHandler)
	s.mux.HandleFunc("GET /api/v1/market/theme-library/{id}", s.themeLibraryDetailHandler)
	s.mux.HandleFunc("GET /api/v1/market/margin-balance", s.marketMarginBalanceHandler)
	s.mux.HandleFunc("GET /api/v1/market/billboard", s.marketBillboardHandler)
	s.mux.HandleFunc("GET /api/v1/market/billboard/detail", s.marketBillboardDetailHandler)
	s.mux.HandleFunc("GET /api/v1/market/futures-position", s.marketFuturesPositionHandler)
	s.mux.HandleFunc("GET /api/v1/market/futures-members", s.marketFuturesMembersHandler)
	s.mux.HandleFunc("GET /api/v1/market/futures-consensus", s.marketFuturesConsensusHandler)
	s.mux.HandleFunc("GET /api/v1/research/announcements", s.marketAnnouncementsHandler)
	s.mux.HandleFunc("GET /api/v1/research/institution-reports", s.marketInstitutionReportsHandler)
	s.mux.HandleFunc("GET /api/v1/research/industries", s.marketIndustryResearchHandler)
	s.mux.HandleFunc("GET /api/v1/research/report-content", s.marketReportContentHandler)
	s.mux.HandleFunc("GET /api/v1/research/announcement-content", s.marketAnnouncementContentHandler)
	s.mux.HandleFunc("GET /api/v1/themes/overview", s.themeOverviewHandler)
	s.mux.HandleFunc("GET /api/v1/themes/index", s.themeIndexHandler)
	s.mux.HandleFunc("GET /api/v1/themes/screen", s.themeScreenHandler)
	s.mux.HandleFunc("GET /api/v1/sector-map", s.sectorMapHandler)
	s.mux.HandleFunc("GET /api/v1/short-term/limit-up-ladder", s.limitUpLadderHandler)
	s.mux.HandleFunc("POST /api/v1/short-term/ladder-theme-ai", s.ladderThemeAIIdentify)
	s.mux.HandleFunc("GET /api/v1/short-term/ladder-theme-ai", s.ladderThemeAIResults)
	s.mux.HandleFunc("GET /api/v1/short-term/emotion-history", s.marketEmotionHistoryHandler)
	s.mux.HandleFunc("GET /api/v1/short-term/mastery", s.masteryIndex)
	s.mux.HandleFunc("GET /api/v1/short-term/mastery/trader", s.masteryTrader)
	s.mux.HandleFunc("POST /api/v1/short-term/mastery/refresh", s.masteryRefresh)
	s.mux.HandleFunc("POST /api/v1/stocks/ai-analysis", s.stockAIAnalysis)
	s.mux.HandleFunc("POST /api/v1/stocks/research", s.stockResearchCreate)
	s.mux.HandleFunc("GET /api/v1/stocks/research", s.stockResearchList)
	s.mux.HandleFunc("GET /api/v1/stocks/research/{id}", s.stockResearchGet)
	s.mux.HandleFunc("DELETE /api/v1/stocks/research/{id}", s.stockResearchDelete)
	s.mux.HandleFunc("POST /api/v1/stocks/research/{id}/cancel", s.stockResearchCancel)
	s.mux.HandleFunc("POST /api/v1/stocks/research/{id}/resume", s.stockResearchResume)
	s.mux.HandleFunc("POST /api/v1/stocks/research/{id}/verify", s.stockResearchVerify)
	s.mux.HandleFunc("GET /api/v1/stocks/research/{id}/snapshot", s.stockResearchSnapshot)
	s.mux.HandleFunc("GET /api/v1/stocks/directory", s.stockDirectoryHandler)
	s.mux.HandleFunc("GET /api/v1/instruments", s.instrumentDirectoryHandler)
	s.mux.HandleFunc("POST /api/v1/instruments/research", s.stockResearchCreate)
	s.mux.HandleFunc("GET /api/v1/instruments/research", s.stockResearchList)
	s.mux.HandleFunc("GET /api/v1/instruments/research/{id}", s.stockResearchGet)
	s.mux.HandleFunc("DELETE /api/v1/instruments/research/{id}", s.stockResearchDelete)
	s.mux.HandleFunc("POST /api/v1/instruments/research/{id}/cancel", s.stockResearchCancel)
	s.mux.HandleFunc("POST /api/v1/instruments/research/{id}/resume", s.stockResearchResume)
	s.mux.HandleFunc("POST /api/v1/instruments/research/{id}/verify", s.stockResearchVerify)
	s.mux.HandleFunc("GET /api/v1/instruments/research/{id}/snapshot", s.stockResearchSnapshot)
	s.mux.HandleFunc("GET /api/v1/stocks/hot-ranks", s.hotStockRanksHandler)
	s.mux.HandleFunc("POST /api/v1/portfolio-inspections/{id}/optimizations", s.portfolioOptimizationCreate)
	s.mux.HandleFunc("GET /api/v1/portfolio-inspections/{id}/optimizations", s.portfolioOptimizationList)
	s.mux.HandleFunc("GET /api/v1/portfolio-optimizations/{id}", s.portfolioOptimizationGet)
	s.mux.HandleFunc("POST /api/v1/portfolio-optimizations/{id}/cancel", s.portfolioOptimizationCancel)
	s.mux.HandleFunc("POST /api/v1/portfolio-optimizations/{id}/resume", s.portfolioOptimizationResume)
	s.mux.HandleFunc("GET /api/v1/portfolio-schedules/{id}", s.portfolioScheduleGet)
	s.mux.HandleFunc("PUT /api/v1/portfolio-schedules/{id}", s.portfolioScheduleSave)
	s.mux.HandleFunc("DELETE /api/v1/portfolio-schedules/{id}", s.portfolioScheduleDelete)
	s.mux.HandleFunc("GET /api/v1/portfolio-inspections", s.portfolioInspectionList)
	s.mux.HandleFunc("POST /api/v1/portfolio-inspections", s.portfolioInspectionCreate)
	s.mux.HandleFunc("GET /api/v1/portfolio-inspections/{id}", s.portfolioInspectionGet)
	s.mux.HandleFunc("DELETE /api/v1/portfolio-inspections/{id}", s.portfolioInspectionDelete)
	s.mux.HandleFunc("POST /api/v1/portfolio-inspections/{id}/resume", s.portfolioInspectionResume)
	s.mux.HandleFunc("POST /api/v1/portfolio-inspections/{id}/bind-plan", s.portfolioInspectionBindPlan)
	s.mux.HandleFunc("POST /api/v1/portfolio-inspections/{id}/cancel", s.portfolioInspectionCancel)
	s.mux.HandleFunc("POST /api/v1/reviews/portfolio-expectations", s.portfolioExpectationCreate)
	s.mux.HandleFunc("GET /api/v1/reviews/portfolio-expectations/latest", s.portfolioExpectationLatest)
	s.mux.HandleFunc("GET /api/v1/reviews/portfolio-expectations/{id}", s.portfolioExpectationGet)
	s.mux.HandleFunc("GET /api/v1/reviews/sources", s.reviewSources)
	s.mux.HandleFunc("GET /api/v1/reviews/zsxq/groups", s.reviewZsxqGroups)
	s.mux.HandleFunc("GET /api/v1/reviews/zsxq/auth/device", s.reviewZsxqAuthDevice)
	s.mux.HandleFunc("POST /api/v1/reviews/zsxq/auth/device", s.reviewZsxqAuthDevice)
	s.mux.HandleFunc("DELETE /api/v1/reviews/zsxq/auth/device", s.reviewZsxqAuthDevice)
	s.mux.HandleFunc("GET /api/v1/reviews/journals", s.reviewJournals)
	s.mux.HandleFunc("POST /api/v1/reviews/journals", s.reviewJournalSave)
	s.mux.HandleFunc("GET /api/v1/reviews/journals/{id}", s.reviewJournal)
	s.mux.HandleFunc("PUT /api/v1/reviews/journals/{id}", s.reviewJournalSave)
	s.mux.HandleFunc("GET /api/v1/reviews/authors", s.reviewAuthors)
	s.mux.HandleFunc("DELETE /api/v1/reviews/authors/{id}", s.reviewAuthorDelete)
	s.mux.HandleFunc("GET /api/v1/reviews/posts", s.reviewPosts)
	s.mux.HandleFunc("GET /api/v1/reviews/posts/{id}", s.reviewPost)
	s.mux.HandleFunc("DELETE /api/v1/reviews/posts/{id}", s.reviewPostDelete)
	s.mux.HandleFunc("GET /api/v1/reviews/daily-summary/schedule", s.reviewScheduleGet)
	s.mux.HandleFunc("PUT /api/v1/reviews/daily-summary/schedule", s.reviewScheduleSave)
	s.mux.HandleFunc("GET /api/v1/reviews/daily-summary", s.reviewDailySummaryGet)
	s.mux.HandleFunc("GET /api/v1/reviews/daily-summary/history", s.reviewDailySummaryHistory)
	s.mux.HandleFunc("POST /api/v1/reviews/daily-summary/anonymize", s.reviewDailySummaryAnonymize)
	s.mux.HandleFunc("GET /api/v1/reviews/daily-summary/window", s.reviewDailySummaryWindow)
	s.mux.HandleFunc("GET /api/v1/reviews/daily-summary/status", s.reviewDailySummaryStatus)
	s.mux.HandleFunc("POST /api/v1/reviews/daily-summary", s.reviewDailySummaryCreate)
	s.mux.HandleFunc("GET /api/v1/reviews/daily-validation", s.reviewDailyValidation)
	s.mux.HandleFunc("GET /api/v1/reviews/daily-validation/status", s.reviewDailyValidationStatus)
	s.mux.HandleFunc("POST /api/v1/reviews/daily-validation", s.reviewDailyValidationCreate)
	s.mux.HandleFunc("POST /api/v1/reviews/import", s.reviewImport)
	s.mux.HandleFunc("GET /api/v1/reviews/subscriptions", s.reviewSubscriptions)
	s.mux.HandleFunc("POST /api/v1/reviews/subscriptions", s.reviewSubscriptionCreate)
	s.mux.HandleFunc("DELETE /api/v1/reviews/subscriptions/{id}", s.reviewSubscriptionDelete)
	s.mux.HandleFunc("POST /api/v1/reviews/sync", s.reviewSyncAll)
	s.mux.HandleFunc("POST /api/v1/reviews/subscriptions/{id}/sync", s.reviewSyncOne)
	s.mux.HandleFunc("POST /api/v1/reviews/posts/{id}/analyze", s.reviewAnalyzePost)
	s.mux.HandleFunc("GET /api/v1/monitor/overview", s.monitorOverview)
	s.mux.HandleFunc("GET /api/v1/monitor/stream", s.monitorStreamHandler)
	s.mux.HandleFunc("GET /api/v1/monitor/targets", s.monitorTargets)
	s.mux.HandleFunc("PUT /api/v1/monitor/inspection-holdings", s.monitorSyncInspectionHoldings)
	s.mux.HandleFunc("GET /api/v1/monitor/sectors", s.monitorSectors)
	s.mux.HandleFunc("GET /api/v1/monitor/stock-suggest", s.monitorSuggest)
	s.mux.HandleFunc("GET /api/v1/monitor/watchlist", s.monitorWatchlistList)
	s.mux.HandleFunc("POST /api/v1/monitor/watchlist", s.monitorWatchlistAdd)
	s.mux.HandleFunc("PATCH /api/v1/monitor/watchlist", s.monitorWatchlistUpdate)
	s.mux.HandleFunc("DELETE /api/v1/monitor/watchlist", s.monitorWatchlistClear)
	s.mux.HandleFunc("DELETE /api/v1/monitor/watchlist/{symbol}", s.monitorWatchlistRemove)
	s.mux.HandleFunc("GET /api/v1/monitor/rules", s.monitorRulesList)
	s.mux.HandleFunc("POST /api/v1/monitor/rules", s.monitorRuleCreate)
	s.mux.HandleFunc("PUT /api/v1/monitor/rules/{id}", s.monitorRuleUpdate)
	s.mux.HandleFunc("DELETE /api/v1/monitor/rules/{id}", s.monitorRuleDelete)
	s.mux.HandleFunc("POST /api/v1/monitor/rules/{id}/toggle", s.monitorRuleToggle)
	s.mux.HandleFunc("POST /api/v1/monitor/rules/test", s.monitorRuleTest)
	s.mux.HandleFunc("POST /api/v1/monitor/rules/{id}/test", s.monitorRuleTest)
	s.mux.HandleFunc("GET /api/v1/monitor/events", s.monitorEventsList)
	s.mux.HandleFunc("DELETE /api/v1/monitor/events/{id}", s.monitorEventDelete)
	s.mux.HandleFunc("DELETE /api/v1/monitor/events", s.monitorEventsClear)
	s.mux.HandleFunc("GET /api/v1/monitor/abnormal", s.monitorAbnormal)
	s.mux.HandleFunc("GET /api/v1/monitor/abnormal/calc", s.monitorAbnormalCalc)
	s.mux.HandleFunc("GET /api/v1/monitor/radar", s.monitorRadar)
	s.mux.HandleFunc("GET /api/v1/monitor/lots", s.monitorLotsList)
	s.mux.HandleFunc("POST /api/v1/monitor/lots", s.monitorLotCreate)
	s.mux.HandleFunc("PUT /api/v1/monitor/lots/{id}", s.monitorLotUpdate)
	s.mux.HandleFunc("DELETE /api/v1/monitor/lots/{id}", s.monitorLotDelete)
	s.mux.HandleFunc("POST /api/v1/monitor/lots/sync", s.monitorLotSync)
	s.mux.HandleFunc("POST /api/v1/monitor/lots/{id}/detach", s.monitorLotDetach)
	s.mux.HandleFunc("GET /api/v1/monitor/settings", s.monitorSettingsGet)
	s.mux.HandleFunc("PUT /api/v1/monitor/settings", s.monitorSettingsUpdate)
	s.mux.HandleFunc("GET /api/v1/monitor/runs", s.monitorRuns)
	s.mux.HandleFunc("GET /api/v1/settings", s.settingsGet)
	s.mux.HandleFunc("GET /api/v1/settings/token-usage", s.tokenUsageSummary)
	s.mux.HandleFunc("GET /api/v1/settings/token-usage/calls", s.tokenUsageCalls)
	s.mux.HandleFunc("POST /api/v1/settings/token-usage", s.tokenUsageRecord)
	s.mux.HandleFunc("PUT /api/v1/settings", s.settingsUpdate)
	s.mux.HandleFunc("GET /api/v1/settings/agent", s.settingsAgentGet)
	s.mux.HandleFunc("PUT /api/v1/settings/agent", s.settingsAgentUpdate)
	s.mux.HandleFunc("POST /api/v1/settings/agent/skills/import", s.settingsAgentSkillImport)
	s.mux.HandleFunc("POST /api/v1/settings/agent/skills/delete", s.settingsAgentSkillDelete)
	s.mux.HandleFunc("POST /api/v1/settings/agent/skills/install-git", s.settingsAgentSkillInstallGit)
	s.mux.HandleFunc("GET /api/v1/settings/agent/skills/market", s.settingsAgentSkillMarket)
	s.mux.HandleFunc("GET /api/v1/settings/agent/skills/market/sources", s.settingsAgentSkillMarketSources)
	s.mux.HandleFunc("POST /api/v1/settings/llm/models", s.settingsLLMModels)
	s.mux.HandleFunc("POST /api/v1/settings/llm/api-key/reveal", s.settingsLLMAPIKeyReveal)
	s.mux.HandleFunc("POST /api/v1/settings/llm/test", s.settingsLLMTest)
	s.mux.HandleFunc("GET /api/v1/settings/notifications", s.settingsNotificationsGet)
	s.mux.HandleFunc("PUT /api/v1/settings/notifications", s.settingsNotificationsUpdate)
	s.mux.HandleFunc("POST /api/v1/settings/notifications/reveal", s.settingsNotificationsReveal)
	s.mux.HandleFunc("POST /api/v1/settings/notifications/test", s.settingsNotificationsTest)
	s.mux.HandleFunc("GET /api/v1/ai/ws", s.aiChatWebSocket)
	s.mux.HandleFunc("POST /api/v1/strategy/inflections/evaluate", s.inflectionEvaluate)
	s.mux.HandleFunc("GET /api/v1/cockpit/status", s.cockpitStatus)
	s.mux.HandleFunc("PUT /api/v1/cockpit/auto-patrol", s.cockpitAutoPatrolUpdate)
	s.mux.HandleFunc("GET /api/v1/cockpit/facts", s.cockpitFacts)
	s.mux.HandleFunc("GET /api/v1/cockpit/briefs", s.cockpitBriefs)
	s.mux.HandleFunc("GET /api/v1/cockpit/briefs/{id}", s.cockpitBrief)
	s.mux.HandleFunc("POST /api/v1/cockpit/briefs", s.cockpitRun)
	s.mux.HandleFunc("GET /api/v1/ws/stream", s.stream)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"name": "easy-stock data foundation",
		"time": time.Now(),
	})
}

func (s *Server) sources(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"sources": s.sourceHealth.load(r.Context())})
}

func (s *Server) realtime(w http.ResponseWriter, r *http.Request) {
	symbolsParam := strings.TrimSpace(r.URL.Query().Get("symbols"))
	if symbolsParam == "" {
		writeError(w, http.StatusBadRequest, "symbols is required")
		return
	}
	symbols, err := foundation.SplitSymbols(symbolsParam)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	quotes, err := s.realtimeProvider.Realtime(r.Context(), symbols)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if r.URL.Query().Get("account_currency") == "CNY" {
		quotes = append([]foundation.Quote(nil), quotes...)
		s.portfolioFX.apply(r.Context(), quotes)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": quotes})
}

func (s *Server) kline(w http.ResponseWriter, r *http.Request) {
	symbol := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if symbol == "" {
		writeError(w, http.StatusBadRequest, "symbol is required")
		return
	}
	period := firstNonEmpty(r.URL.Query().Get("period"), "day")
	limit := 120
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		limit = parsed
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	lines, err := s.loadKLine(ctx, symbol, period, limit)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": lines})
}

func (s *Server) klineBatch(w http.ResponseWriter, r *http.Request) {
	symbolsParam := strings.TrimSpace(r.URL.Query().Get("symbols"))
	if symbolsParam == "" {
		writeError(w, http.StatusBadRequest, "symbols is required")
		return
	}
	symbols, err := foundation.SplitSymbols(symbolsParam)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(symbols) > 30 {
		writeError(w, http.StatusBadRequest, "batch kline supports at most 30 symbols")
		return
	}
	period := firstNonEmpty(r.URL.Query().Get("period"), "day")
	limit := 40
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, parseErr := strconv.Atoi(raw)
		if parseErr != nil || parsed <= 0 || parsed > 240 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 240")
			return
		}
		limit = parsed
	}

	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	data := make(map[string][]foundation.KLine, len(symbols))
	errorsBySymbol := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	semaphore := make(chan struct{}, 4)
	for _, symbol := range symbols {
		symbol := symbol
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				mu.Lock()
				errorsBySymbol[symbol] = ctx.Err().Error()
				mu.Unlock()
				return
			}
			lines, loadErr := s.loadKLine(ctx, symbol, period, limit)
			mu.Lock()
			defer mu.Unlock()
			if loadErr != nil {
				errorsBySymbol[symbol] = loadErr.Error()
				return
			}
			data[symbol] = lines
		}()
	}
	wg.Wait()
	if len(data) == 0 {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "all batch kline requests failed", "errors": errorsBySymbol})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "errors": errorsBySymbol})
}

func (s *Server) loadKLine(ctx context.Context, symbol string, period string, limit int) ([]foundation.KLine, error) {
	provider := s.marketKLine
	if provider == nil {
		provider = newMarketKLineChain(nil, newKLineChain(s.kLinePrimary, s.kLineFallback))
	}
	lines, err := provider.KLine(ctx, symbol, period, limit)
	if err != nil {
		return nil, err
	}
	return normalizeKLinePeriod(lines, period), nil
}

func normalizeKLinePeriod(lines []foundation.KLine, period string) []foundation.KLine {
	if strings.TrimSpace(period) != "1" || len(lines) == 0 {
		return lines
	}

	chinaTime := time.FixedZone("Asia/Shanghai", 8*60*60)
	latestTime := time.Time{}
	for _, line := range lines {
		if !line.Time.IsZero() && line.Time.After(latestTime) {
			latestTime = line.Time
		}
	}
	if latestTime.IsZero() {
		return lines
	}

	latestDate := latestTime.In(chinaTime).Format("2006-01-02")
	previousTime := time.Time{}
	previousClose := 0.0
	for _, line := range lines {
		if line.Time.IsZero() || line.Time.In(chinaTime).Format("2006-01-02") == latestDate {
			continue
		}
		if line.Close > 0 && line.Time.Before(latestTime) && line.Time.After(previousTime) {
			previousTime = line.Time
			previousClose = line.Close
		}
	}

	filtered := make([]foundation.KLine, 0, len(lines))
	for _, line := range lines {
		if line.Time.IsZero() || line.Time.In(chinaTime).Format("2006-01-02") != latestDate {
			continue
		}
		if line.PreviousClose <= 0 && previousClose > 0 {
			line.PreviousClose = previousClose
		}
		filtered = append(filtered, line)
	}
	if len(filtered) == 0 {
		return lines
	}
	return filtered
}

func (s *Server) news(w http.ResponseWriter, r *http.Request) {
	source := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("source")))
	if source == "" {
		source = "cls"
	}
	if source != "cls" {
		writeError(w, http.StatusBadRequest, "unsupported news source")
		return
	}
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		limit = parsed
	}
	items, err := s.newsProvider.LatestNews(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (s *Server) sectorMapHandler(w http.ResponseWriter, r *http.Request) {
	theme := strings.TrimSpace(r.URL.Query().Get("theme"))
	if theme == "" {
		theme = "semiconductor_materials"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	sectorMap, err := s.sectorMap.Build(ctx, theme)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": sectorMap})
}

func (s *Server) themeOverviewHandler(w http.ResponseWriter, r *http.Request) {
	if s.themeOverview == nil {
		writeError(w, http.StatusServiceUnavailable, "theme overview provider is unavailable")
		return
	}
	if r.URL.Query().Get("delivery") == "progressive" {
		s.progressiveThemeOverview(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	items, meta, err := s.themeOverview.Overviews(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items, "meta": meta})
}

func (s *Server) inflectionEvaluate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request inflection.EvaluationRequest
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid inflection request: "+err.Error())
		return
	}
	if err := ensureJSONEOF(decoder); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	result, err := s.inflection.Evaluate(request)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err == io.EOF {
		return nil
	} else if err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

func writeError(w http.ResponseWriter, status int, message string) {
	if status >= http.StatusInternalServerError {
		log.Printf("level=error event=http_error status=%d message=%q", status, runtimelog.Redact(message))
	}
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (s *Server) RunMonitorEngine(ctx context.Context) {
	if s.monitor == nil {
		return
	}
	s.logSchedulerLifecycle(ctx, "monitor", "engine", func() {
		s.monitor.Run(ctx)
	})
}
