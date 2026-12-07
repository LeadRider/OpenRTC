package com.leadrider.openrtc.data

import android.content.Context
import android.util.Log

/**
 * Persists the last configuration between launches.
 *
 * The JSON payload is encrypted with an Android Keystore AES-GCM key. Older
 * builds stored the payload in [LEGACY_PREFERENCES] as plaintext; such values
 * are migrated on first load and removed after a successful encrypted save.
 */
class ConfigStore(context: Context) {
    private val preferences =
        context.getSharedPreferences(PREFERENCES, Context.MODE_PRIVATE)
    private val legacyPreferences =
        context.getSharedPreferences(LEGACY_PREFERENCES, Context.MODE_PRIVATE)
    private val crypto = ConfigCrypto()

    fun load(): AppConfig {
        val encrypted = preferences.getString(KEY_ENCRYPTED, null)
        if (encrypted != null) {
            val config = runCatching {
                AppConfig.fromJson(crypto.decrypt(encrypted))
            }.getOrElse { error ->
                Log.e(TAG, "could not decrypt stored configuration", error)
                null
            }
            if (config != null) return config
        }

        val legacy = legacyPreferences.getString(KEY_LEGACY, null)
            ?: return AppConfig()
        val config = runCatching { AppConfig.fromJson(legacy) }
            .getOrElse { error ->
                Log.e(TAG, "could not parse legacy configuration", error)
                AppConfig()
            }
        if (save(config)) {
            legacyPreferences.edit().clear().apply()
        }
        return config
    }

    /** Returns true when the encrypted value was written to disk. */
    fun save(config: AppConfig): Boolean {
        val encrypted = runCatching { crypto.encrypt(config.toJson()) }
            .getOrElse { error ->
                Log.e(TAG, "could not encrypt configuration", error)
                return false
            }

        preferences.edit()
            .putString(KEY_ENCRYPTED, encrypted)
            .apply()
        return true
    }

    private companion object {
        const val TAG = "OpenRTC.Config"

        const val PREFERENCES = "openrtc.config.secure"
        const val KEY_ENCRYPTED = "config.v1"

        /** Preferences file used by builds before Keystore-backed storage. */
        const val LEGACY_PREFERENCES = "openrtc.config"
        const val KEY_LEGACY = "config"
    }
}
