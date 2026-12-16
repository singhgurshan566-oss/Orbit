
package com.orbit.expensetracker;

import android.Manifest;

import com.getcapacitor.JSObject;
import com.getcapacitor.PermissionState;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;
import com.getcapacitor.annotation.Permission;
import com.getcapacitor.annotation.PermissionCallback;

@CapacitorPlugin(name = "OrbitSms", permissions = {
        @Permission(alias = "sms", strings = { Manifest.permission.RECEIVE_SMS })
})
public class OrbitSmsPlugin extends Plugin {

    @PluginMethod
    public void checkSmsPermission(PluginCall call) {
        JSObject result = new JSObject();
        result.put(
                "granted",
                getPermissionState("sms") == PermissionState.GRANTED);
        call.resolve(result);
    }

    @PluginMethod
    public void requestSmsPermission(PluginCall call) {
        if (getPermissionState("sms") == PermissionState.GRANTED) {
            JSObject result = new JSObject();
            result.put("granted", true);
            call.resolve(result);
            return;
        }

        requestPermissionForAlias("sms", call, "smsPermissionCallback");
    }

    @PermissionCallback
    private void smsPermissionCallback(PluginCall call) {
        JSObject result = new JSObject();
        result.put(
                "granted",
                getPermissionState("sms") == PermissionState.GRANTED);
        call.resolve(result);
    }

    @PluginMethod
    public void configureForwarding(PluginCall call) {
        if (getPermissionState("sms") != PermissionState.GRANTED) {
            call.reject("SMS permission is required.");
            return;
        }

        String serverUrl = call.getString("serverUrl");
        String ingestKey = call.getString("key");

        if (serverUrl == null || ingestKey == null ||
                serverUrl.trim().isEmpty() || ingestKey.trim().isEmpty()) {
            call.reject("Server URL and private key are required.");
            return;
        }

        serverUrl = serverUrl.trim();

        boolean isHttps = serverUrl.startsWith("https://");
        boolean isLocalHttp = serverUrl.matches("http://(localhost|127\\.0\\.0\\.1|192\\.168\\.[0-9.]+)(:\\d+)?/?");

        if (!isHttps && !isLocalHttp) {
            call.reject("Use HTTPS, or a local HTTP address for development.");
            return;
        }

        try {
            OrbitSmsSecureStore.save(
                    getContext(),
                    serverUrl,
                    ingestKey.trim());

            JSObject result = new JSObject();
            result.put("enabled", true);
            call.resolve(result);
        } catch (Exception e) {
            call.reject("Could not securely save forwarding settings.");
        }
    }

    @PluginMethod
    public void disableForwarding(PluginCall call) {
        OrbitSmsSecureStore.clear(getContext());

        JSObject result = new JSObject();
        result.put("enabled", false);
        call.resolve(result);
    }

    @PluginMethod
    public void isForwardingEnabled(PluginCall call) {
        try {
            String server = OrbitSmsSecureStore.getServerUrl(getContext());
            String key = OrbitSmsSecureStore.getIngestKey(getContext());

            JSObject result = new JSObject();
            result.put(
                    "enabled",
                    server != null && key != null);
            call.resolve(result);
        } catch (Exception e) {
            call.reject("Could not read forwarding settings.");
        }
    }
}
