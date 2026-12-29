package httpapi

import (
	"fmt"
	"strings"

	"easy-stock/backend/internal/notification"
	"easy-stock/backend/internal/portfolioinspection"
	"easy-stock/backend/internal/stockanalysis"
)

func (s *Server) notifyStockResearch(job stockanalysis.ResearchJob) {
	if job.Status == "cancelled" || job.Request.AnalysisLevel == stockanalysis.ResearchLevelQuantitative {
		return
	}
	failed := job.Status != "succeeded"
	status := "完成"
	if failed {
		status = "未完成"
	}
	label := "个股研究"
	if job.Request.InstrumentType == "etf" {
		label = "ETF研究"
	}
	target := strings.TrimSpace(job.Request.Symbol)
	if job.Analysis != nil && strings.TrimSpace(job.Analysis.Name) != "" {
		if target != "" {
			target = fmt.Sprintf("%s（%s）", strings.TrimSpace(job.Analysis.Name), target)
		} else {
			target = strings.TrimSpace(job.Analysis.Name)
		}
	}
	title := "easy-stock " + label + status
	if target != "" {
		title = fmt.Sprintf("easy-stock · %s %s%s", target, label, status)
	}
	s.notifications.Publish(notification.Event{Kind: "stock_research", Failed: failed, Message: notification.Message{
		Title: title,
		Text:  stockanalysis.NotificationMarkdown(job),
	}})
}

func (s *Server) notifyPortfolioInspection(job portfolioinspection.Job) {
	if job.Status == "cancelled" {
		return
	}
	failed := job.Status != "succeeded"
	status := "完成"
	if failed {
		status = "未完成"
	}
	var channels []string
	if job.ScheduleID != "" {
		channels = append([]string{}, job.NotificationChannels...)
	}
	title := "easy-stock 持仓巡检" + status
	if plan := strings.TrimSpace(job.Request.PortfolioPlanName); plan != "" {
		title = fmt.Sprintf("easy-stock · %s 持仓巡检%s", plan, status)
	}
	s.notifications.Publish(notification.Event{Channels: channels, Kind: "portfolio_inspection", Failed: failed, Message: notification.Message{
		Title: title,
		Text:  portfolioinspection.NotificationMarkdown(job),
	}})
}
