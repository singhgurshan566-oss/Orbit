
package com.orbit.expensetracker;

import android.content.Context;
import android.util.Log;
import org.json.JSONObject;
import android.content.BroadcastReceiver;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class OrbitSmsForwarder {
    private static final String TAG = "OrbitSmsForwarder";
    private static final ExecutorService EXECUTOR = Executors.newSingleThreadExecutor();

    private OrbitSmsForwarder() {
    }

    public static void forward(
            Context context,
            String sms,
            BroadcastReceiver.PendingResult pending) {
        Context appContext = context.getApplicationContext();

        EXECUTOR.execute(() -> {
            try {
                String server = OrbitSmsSecureStore.getServerUrl(appContext);
                String key = OrbitSmsSecureStore.getIngestKey(appContext);
                if (server == null || key == null) {
                    Log.w(TAG, "Forwarding configuration is missing.");
                    return;
                }

                String endpoint = server.replaceAll("/+$", "")
                        + "/ingest/" + key;

                JSONObject body = new JSONObject();
                body.put("text", sms);

                byte[] payload = body.toString()
                        .getBytes(StandardCharsets.UTF_8);

                HttpURLConnection connection = (HttpURLConnection) new URL(endpoint).openConnection();

                try {
                    connection.setRequestMethod("POST");
                    connection.setConnectTimeout(10000);
                    connection.setReadTimeout(10000);
                    connection.setDoOutput(true);
                    connection.setRequestProperty(
                            "Content-Type", "application/json; charset=utf-8");
                    connection.setFixedLengthStreamingMode(payload.length);

                    try (OutputStream output = connection.getOutputStream()) {
                        output.write(payload);
                    }

                    // Read the response without logging the SMS or private key.
                    int status = connection.getResponseCode();
                    Log.i(TAG, "Server response code: " + status);
                    if (status >= 200 && status < 300) {
                        connection.getInputStream().close();
                    } else {
                        if (connection.getErrorStream() != null) {
                            connection.getErrorStream().close();
                        }
                    }
                } finally {
                    connection.disconnect();
                }
            } catch (Exception e) {
                Log.e(TAG, "Forwarding failed: " + e.getClass().getSimpleName());
                // Never log SMS contents or the private ingestion key.
            } finally {
                pending.finish();
            }
        });
    }
}
