
package com.orbit.expensetracker;

import android.content.Context;
import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;

import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;

import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

public final class OrbitSmsSecureStore {

    private static final String STORE = "orbit_sms_secure";
    private static final String ALIAS = "orbit_sms_key";
    private static final String URL = "server_url";
    private static final String KEY = "ingest_key";

    private OrbitSmsSecureStore() {
    }

    private static SecretKey getSecretKey() throws Exception {
        KeyStore keyStore = KeyStore.getInstance("AndroidKeyStore");
        keyStore.load(null);

        if (keyStore.containsAlias(ALIAS)) {
            return ((KeyStore.SecretKeyEntry) keyStore.getEntry(ALIAS, null)).getSecretKey();
        }

        KeyGenerator generator = KeyGenerator.getInstance(
                KeyProperties.KEY_ALGORITHM_AES,
                "AndroidKeyStore");

        generator.init(new KeyGenParameterSpec.Builder(
                ALIAS,
                KeyProperties.PURPOSE_ENCRYPT |
                        KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setRandomizedEncryptionRequired(true)
                .build());

        return generator.generateKey();
    }

    private static String encrypt(String value) throws Exception {
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.ENCRYPT_MODE, getSecretKey());

        byte[] iv = cipher.getIV();
        byte[] encrypted = cipher.doFinal(
                value.getBytes(StandardCharsets.UTF_8));

        ByteBuffer buffer = ByteBuffer.allocate(
                iv.length + encrypted.length);

        buffer.put(iv);
        buffer.put(encrypted);

        return Base64.encodeToString(buffer.array(), Base64.NO_WRAP);
    }

    private static String decrypt(String value) throws Exception {
        byte[] data = Base64.decode(value, Base64.NO_WRAP);

        ByteBuffer buffer = ByteBuffer.wrap(data);
        byte[] iv = new byte[12];
        buffer.get(iv);

        byte[] encrypted = new byte[buffer.remaining()];
        buffer.get(encrypted);

        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(
                Cipher.DECRYPT_MODE,
                getSecretKey(),
                new GCMParameterSpec(128, iv));

        return new String(
                cipher.doFinal(encrypted),
                StandardCharsets.UTF_8);
    }

    public static void save(
            Context context,
            String serverUrl,
            String ingestKey) throws Exception {

        String encryptedUrl = encrypt(serverUrl);
        String encryptedKey = encrypt(ingestKey);

        preferences(context).edit()
                .putString(URL, encryptedUrl)
                .putString(KEY, encryptedKey)
                .apply();
    }

    public static String getServerUrl(Context context) throws Exception {
        String value = preferences(context).getString(URL, null);
        return value == null ? null : decrypt(value);
    }

    public static String getIngestKey(Context context) throws Exception {
        String value = preferences(context).getString(KEY, null);
        return value == null ? null : decrypt(value);
    }

    public static void clear(Context context) {
        preferences(context).edit().clear().apply();

        try {
            KeyStore keyStore = KeyStore.getInstance("AndroidKeyStore");
            keyStore.load(null);

            if (keyStore.containsAlias(ALIAS)) {
                keyStore.deleteEntry(ALIAS);
            }
        } catch (Exception ignored) {
            // Do not expose secrets or credentials in logs.
        }
    }

    private static SharedPreferences preferences(Context context) {
        return context.getSharedPreferences(STORE, Context.MODE_PRIVATE);
    }
}
