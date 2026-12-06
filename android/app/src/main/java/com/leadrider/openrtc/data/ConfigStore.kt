package com.leadrider.openrtc.data

import android.content.Context

/** Persists the last configuration between launches. */
class ConfigStore(context: Context) {
    private val preferences =
        context.getSharedPreferences("openrtc.config", Context.MODE_PRIVATE)

    fun load(): AppConfig {
        val text = preferences.getString(KEY_CONFIG, null) ?: return AppConfig()
        return runCatching { AppConfig.fromJson(text) }.getOrElse { AppConfig() }
    }

    fun save(config: AppConfig) {
        preferences.edit().putString(KEY_CONFIG, config.toJson()).apply()
    }

    private companion object {
        const val KEY_CONFIG = "config"
    }
}
