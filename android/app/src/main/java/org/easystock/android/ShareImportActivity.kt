package org.easystock.android

import android.content.Intent
import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.launch

/**
 * Receives shared links from WeChat, Xueqiu, Taoguba, X, or mobile browsers via
 * Android's system share sheet (`ACTION_SEND`) and imports them straight into
 * easy-stock's local Review Diary (`/api/v1/reviews/import`).
 */
class ShareImportActivity : ComponentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = application as EasyStockApplication

        val sharedText = intent?.getStringExtra(Intent.EXTRA_TEXT).orEmpty()
        val url = URL_REGEX.find(sharedText)?.value
        if (url.isNullOrBlank()) {
            Toast.makeText(this, "未在分享内容中检测到文章链接", Toast.LENGTH_SHORT).show()
            finish()
            return
        }

        lifecycleScope.launch {
            val result = app.apiClient.importReviewUrl(url)
            result.onSuccess {
                Toast.makeText(this@ShareImportActivity, "已导入到 easy-stock 复盘日记", Toast.LENGTH_LONG).show()
                startActivity(
                    Intent(this@ShareImportActivity, MainActivity::class.java).apply {
                        putExtra(MainActivity.EXTRA_INITIAL_TAB, MainActivity.TAB_REVIEWS)
                        flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
                    },
                )
            }.onFailure { err ->
                Toast.makeText(
                    this@ShareImportActivity,
                    "导入失败：${err.message ?: "请先启动主应用"}",
                    Toast.LENGTH_LONG,
                ).show()
            }
            finish()
        }
    }

    private companion object {
        val URL_REGEX = Regex("""https?://[^\s\u4e00-\u9fff]+""")
    }
}
