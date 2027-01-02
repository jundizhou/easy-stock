package org.easystock.android

import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.webkit.CookieManager
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.ui.Modifier
import androidx.compose.ui.viewinterop.AndroidView
import org.easystock.android.ui.theme.EasyStockTheme
import org.easystock.core.bridges.EastmoneySessionBridge

/**
 * Visible WebView login screen for Xueqiu / Taoguba / X so the user can sign in
 * or pass interactive verification challenges; cookies are flushed and reused
 * by `ReviewWebViewBridge`.
 */
class ReviewLoginActivity : ComponentActivity() {

    @OptIn(ExperimentalMaterial3Api::class)
    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val source = intent.getStringExtra(EXTRA_SOURCE).orEmpty().ifBlank { "xueqiu" }
        val targetUrl = intent.getStringExtra(EXTRA_URL).orEmpty().ifBlank {
            when (source) {
                "taoguba" -> "https://www.tgb.cn/"
                "x" -> "https://x.com/i/flow/login"
                else -> "https://xueqiu.com/"
            }
        }
        val title = when (source) {
            "taoguba" -> "淘股吧登录授权"
            "x" -> "X 登录授权"
            else -> "雪球登录授权"
        }

        setContent {
            EasyStockTheme {
                Scaffold(
                    topBar = {
                        TopAppBar(
                            title = { Text(title) },
                            navigationIcon = {
                                IconButton(onClick = { finish() }) {
                                    Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                                }
                            },
                            actions = {
                                IconButton(
                                    onClick = {
                                        CookieManager.getInstance().flush()
                                        finish()
                                    },
                                ) {
                                    Icon(Icons.Filled.Check, contentDescription = "完成")
                                }
                            },
                        )
                    },
                ) { padding ->
                    AndroidView(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(padding),
                        factory = { ctx ->
                            WebView(ctx).apply {
                                CookieManager.getInstance().setAcceptCookie(true)
                                CookieManager.getInstance().setAcceptThirdPartyCookies(this, true)
                                settings.apply {
                                    javaScriptEnabled = true
                                    domStorageEnabled = true
                                    cacheMode = WebSettings.LOAD_DEFAULT
                                    userAgentString = EastmoneySessionBridge.DESKTOP_CHROME_UA
                                }
                                webViewClient = WebViewClient()
                                loadUrl(targetUrl)
                            }
                        },
                    )
                }
            }
        }
    }

    override fun onStop() {
        super.onStop()
        CookieManager.getInstance().flush()
    }

    companion object {
        private const val EXTRA_SOURCE = "source"
        private const val EXTRA_URL = "url"

        fun createIntent(context: Context, source: String, url: String = ""): Intent =
            Intent(context, ReviewLoginActivity::class.java).apply {
                putExtra(EXTRA_SOURCE, source)
                putExtra(EXTRA_URL, url)
            }
    }
}
