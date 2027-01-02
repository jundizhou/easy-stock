package org.easystock.core.backend

import android.content.Context
import android.content.SharedPreferences
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey

/**
 * Hardware-backed Android Keystore storage for connection mode, companion
 * server credentials, and mobile monitoring preferences.
 */
class SecurePreferences(context: Context) {

    private val prefs: SharedPreferences = runCatching {
        val masterKey = MasterKey.Builder(context)
            .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
            .build()
        EncryptedSharedPreferences.create(
            context,
            "easy_stock_secure_prefs",
            masterKey,
            EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
            EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM,
        )
    }.getOrElse {
        // Fallback for emulators without keystore support.
        context.getSharedPreferences("easy_stock_prefs_fallback", Context.MODE_PRIVATE)
    }

    var connectionMode: ConnectionMode
        get() = runCatching {
            ConnectionMode.valueOf(prefs.getString(KEY_MODE, ConnectionMode.LOCAL_EMBEDDED.name) ?: ConnectionMode.LOCAL_EMBEDDED.name)
        }.getOrDefault(ConnectionMode.LOCAL_EMBEDDED)
        set(value) {
            prefs.edit().putString(KEY_MODE, value.name).apply()
        }

    var companionUrl: String
        get() = prefs.getString(KEY_COMPANION_URL, "") ?: ""
        set(value) {
            prefs.edit().putString(KEY_COMPANION_URL, value.trim().trimEnd('/')).apply()
        }

    var companionToken: String
        get() = prefs.getString(KEY_COMPANION_TOKEN, "") ?: ""
        set(value) {
            prefs.edit().putString(KEY_COMPANION_TOKEN, value.trim()).apply()
        }

    var tradingHoursMonitorEnabled: Boolean
        get() = prefs.getBoolean(KEY_MONITOR_ENABLED, false)
        set(value) {
            prefs.edit().putBoolean(KEY_MONITOR_ENABLED, value).apply()
        }

    var privacyMaskEnabled: Boolean
        get() = prefs.getBoolean(KEY_PRIVACY_MASK, false)
        set(value) {
            prefs.edit().putBoolean(KEY_PRIVACY_MASK, value).apply()
        }

    var themeMode: String
        get() = prefs.getString(KEY_THEME_MODE, "system") ?: "system"
        set(value) {
            prefs.edit().putString(KEY_THEME_MODE, value).apply()
        }

    private companion object {
        const val KEY_MODE = "connection_mode"
        const val KEY_COMPANION_URL = "companion_url"
        const val KEY_COMPANION_TOKEN = "companion_token"
        const val KEY_MONITOR_ENABLED = "trading_hours_monitor"
        const val KEY_PRIVACY_MASK = "privacy_mask"
        const val KEY_THEME_MODE = "theme_mode"
    }
}
