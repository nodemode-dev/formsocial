package ai.nodemode.formsocial

import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.content.ContentResolver
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Color
import android.hardware.input.InputManager
import android.net.Uri
import android.os.Bundle
import android.provider.DocumentsContract
import android.view.InputDevice
import android.view.View
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.URLUtil
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.TextView
import android.widget.Toast
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.browser.customtabs.CustomTabsIntent
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.webkit.ScriptHandler
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.URLConnection
import java.util.concurrent.Executors

class MainActivity : AppCompatActivity() {
    private lateinit var root: FrameLayout
    private var web: WebView? = null
    private var origin: String? = null
    private var shown = false
    private var loaded = false
    private var failed = false
    private val incoming = mutableListOf<JSONObject>()
    private val io = Executors.newSingleThreadExecutor()
    private var choosing: ValueCallback<Array<Uri>>? = null
    private var saving: String? = null
    private var savingText: Pair<String, String>? = null
    private var savingToken: String? = null
    private var later: Pair<String, Uri>? = null
    private var form = ""
    private var platform: ScriptHandler? = null
    private var asking: String? = null

    private val engine: Engine get() = (application as FormsocialApp).engine

    private val allow = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        asking?.let { done(it, if (granted) "yes" else "") }
        asking = null
    }

    private val devices = object : InputManager.InputDeviceListener {
        override fun onInputDeviceAdded(deviceId: Int) = reform()
        override fun onInputDeviceRemoved(deviceId: Int) = reform()
        override fun onInputDeviceChanged(deviceId: Int) = reform()
    }

    private val chooser = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        val callback = choosing ?: return@registerForActivityResult
        choosing = null
        val data = result.data
        val clips = data?.clipData
        val picked = when {
            result.resultCode != RESULT_OK -> null
            clips != null -> Array(clips.itemCount) { clips.getItemAt(it).uri }
            data?.data != null -> arrayOf(data.data!!)
            else -> null
        }
        callback.onReceiveValue(picked)
    }

    private val saver = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        val from = saving
        val text = savingText
        val token = savingToken
        saving = null
        savingText = null
        savingToken = null
        val uri = result.data?.data
        if (result.resultCode != RESULT_OK || uri == null) {
            text?.let { done(it.first, "") }
            token?.let { done(it, "") }
            return@registerForActivityResult
        }
        if (from != null && from.startsWith("/") && !loaded) {
            later = from to uri
            if (failed) dropLater()
            return@registerForActivityResult
        }
        finishSave(uri, from, text, token)
    }

    private fun finishSave(uri: Uri, from: String?, text: Pair<String, String>?, token: String?) {
        val url = if (from != null && from.startsWith("/")) origin.orEmpty() + from else from
        io.execute {
            val ok = when {
                text != null -> Files.writeText(this, text.second, uri)
                url != null -> Files.download(this, url, uri)
                else -> false
            }
            if (!ok) runCatching { DocumentsContract.deleteDocument(contentResolver, uri) }
            runOnUiThread {
                text?.let { done(it.first, if (ok) "ok" else "") }
                token?.let { done(it, if (ok) "ok" else "") }
                if (!ok) Toast.makeText(this, R.string.save_failed, Toast.LENGTH_LONG).show()
            }
        }
    }

    private fun dropLater() {
        val (_, uri) = later ?: return
        later = null
        finishSave(uri, null, null, null)
    }

    private fun held(): File = File(cacheDir, "pending-save")

    private fun pathOf(address: String): String {
        if (address.startsWith("/")) return address
        val uri = Uri.parse(address)
        return uri.encodedPath.orEmpty() + (uri.encodedQuery?.let { "?$it" } ?: "")
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        saving?.let { outState.putString("save.path", pathOf(it)) }
        savingText?.let { text ->
            if (runCatching { held().writeText(text.second) }.isSuccess) outState.putBoolean("save.text", true)
        }
        later?.let {
            outState.putString("save.path", it.first)
            outState.putParcelable("save.to", it.second)
        }
    }

    private fun restoreSave(state: Bundle) {
        val path = state.getString("save.path")
        val to = state.getParcelable("save.to", Uri::class.java)
        if (path != null && to != null) later = path to to else saving = path
        if (state.getBoolean("save.text")) savingText = runCatching { "" to held().readText() }.getOrNull()
        held().delete()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        root = FrameLayout(this).apply { setBackgroundColor(Color.rgb(10, 10, 10)) }
        setContentView(root)
        ViewCompat.setOnApplyWindowInsetsListener(root) { view, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout() or WindowInsetsCompat.Type.ime())
            view.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            WindowInsetsCompat.CONSUMED
        }
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                moveTaskToBack(true)
            }
        })
        savedInstanceState?.let { restoreSave(it) }
        if (savedInstanceState == null) Files.clean(this)
        if (savedInstanceState == null && intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY == 0) take(intent)
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
            say(getString(R.string.webview_old))
            dropLater()
            return
        }
        engine.onStopped = { say(getString(R.string.engine_stopped)) }
        start()
    }

    private fun start() {
        engine.whenReady { result ->
            result.onSuccess { open(it) }.onFailure {
                failed = true
                dropLater()
                say(if (it is Engine.StartError && it.plain) it.message.orEmpty() else getString(R.string.engine_failed, it.message ?: it.javaClass.simpleName))
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        take(intent)
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        reform()
    }

    override fun onStart() {
        super.onStart()
        (getSystemService(INPUT_SERVICE) as InputManager).registerInputDeviceListener(devices, null)
        reform()
        if (failed) {
            failed = false
            start()
        }
    }

    override fun onStop() {
        (getSystemService(INPUT_SERVICE) as InputManager).unregisterInputDeviceListener(devices)
        super.onStop()
    }

    override fun onDestroy() {
        engine.onStopped = null
        web?.let {
            root.removeView(it)
            it.destroy()
        }
        web = null
        super.onDestroy()
    }

    private fun pointer(): Boolean = InputDevice.getDeviceIds().any { id ->
        InputDevice.getDevice(id)?.let { !it.isVirtual && (it.supportsSource(InputDevice.SOURCE_MOUSE) || it.supportsSource(InputDevice.SOURCE_TOUCHPAD)) } == true
    }

    private fun formFactor(): String {
        val wide = resources.configuration.screenWidthDp
        return when {
            wide >= 1024 && pointer() -> "desktop"
            wide >= 600 -> "tablet"
            else -> "phone"
        }
    }

    private fun platformScript(): String = "window.__FORM_PLATFORM__ = Object.freeze({os: \"android\", form: \"$form\"});"

    private fun reform() {
        val now = formFactor()
        if (now == form) return
        form = now
        val view = web ?: return
        val here = origin ?: return
        platform?.remove()
        platform = WebViewCompat.addDocumentStartJavaScript(view, platformScript(), setOf(here))
        view.evaluateJavascript("${platformScript()}document.documentElement.setAttribute('data-form', '$form');window.dispatchEvent(new CustomEvent('form-platform'));", null)
    }

    private fun say(text: String) {
        web?.let {
            root.removeView(it)
            it.destroy()
        }
        web = null
        root.removeAllViews()
        root.addView(TextView(this).apply {
            setTextColor(Color.rgb(237, 237, 237))
            textSize = 16f
            setPadding(48, 48, 48, 48)
            this.text = text
        })
    }

    private fun take(intent: Intent?) {
        if (intent == null) return
        val uris: List<Uri> = when (intent.action) {
            Intent.ACTION_VIEW -> listOfNotNull(intent.data)
            Intent.ACTION_SEND -> listOfNotNull(intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java))
            Intent.ACTION_SEND_MULTIPLE -> intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM, Uri::class.java).orEmpty()
            else -> emptyList()
        }.filter { it.scheme == ContentResolver.SCHEME_CONTENT }
        if (uris.isEmpty()) return
        intent.action = Intent.ACTION_MAIN
        io.execute {
            val batch = "b${System.nanoTime()}"
            var used = 0L
            var taken = 0
            for (uri in uris.take(Files.MAX_FILES)) {
                val file = Files.incoming(this, uri, Files.MAX_TOTAL - used) ?: continue
                used += file.getLong("size")
                taken++
                file.put("batch", batch)
                runOnUiThread { deliver(file) }
            }
            runOnUiThread {
                deliver(JSONObject().put("batch", batch).put("end", true))
                when {
                    taken == 0 -> Toast.makeText(this, R.string.open_failed, Toast.LENGTH_LONG).show()
                    taken < uris.size -> Toast.makeText(this, getString(R.string.open_some, taken, uris.size), Toast.LENGTH_LONG).show()
                }
            }
        }
    }

    private fun deliver(item: JSONObject) {
        if (loaded) hand(item) else incoming.add(item)
    }

    private fun hand(item: JSONObject) {
        web?.evaluateJavascript("(window.__formsocialQ=window.__formsocialQ||[]).push($item);window.__formsocialDrain&&window.__formsocialDrain()", null)
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun open(address: Engine.Address) {
        origin = address.origin
        val view = WebView(this)
        web = view
        view.setBackgroundColor(Color.rgb(10, 10, 10))
        view.visibility = View.INVISIBLE
        view.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            allowFileAccess = false
            allowContentAccess = true
            setSupportMultipleWindows(false)
            setSupportZoom(false)
            builtInZoomControls = false
            displayZoomControls = false
            textZoom = 100
            mediaPlaybackRequiresUserGesture = true
            userAgentString = "$userAgentString FormSocial-Android/${BuildConfig.VERSION_NAME}"
        }
        form = formFactor()
        platform = WebViewCompat.addDocumentStartJavaScript(view, platformScript(), setOf(address.origin))
        view.addJavascriptInterface(Bridge(), "FormsocialAndroid")
        view.setDownloadListener { url, _, disposition, mime, _ ->
            if (!ours(Uri.parse(url))) return@setDownloadListener
            savingText?.let { done(it.first, "") }
            savingToken?.let { done(it, "") }
            saving = url
            savingText = null
            savingToken = null
            val ask = Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
                .setType(mime.ifBlank { "application/octet-stream" })
                .putExtra(Intent.EXTRA_TITLE, URLUtil.guessFileName(url, disposition, mime))
            try {
                saver.launch(ask)
            } catch (_: ActivityNotFoundException) {
                saving = null
            }
        }
        view.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                if (ours(request.url)) return false
                runCatching { startActivity(Intent(Intent.ACTION_VIEW, request.url).addCategory(Intent.CATEGORY_BROWSABLE)) }
                return true
            }

            override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
                val url = request.url
                val path = url.path ?: return null
                if (!ours(url) || !path.startsWith(INCOMING)) return null
                val stream = Files.take(this@MainActivity, path.removePrefix(INCOMING))
                    ?: return WebResourceResponse("text/plain", "utf-8", 404, "Not Found", emptyMap(), null)
                return WebResourceResponse("application/octet-stream", null, 200, "OK", mapOf("Cache-Control" to "no-store"), stream)
            }

            override fun onPageFinished(view: WebView, url: String?) {
                if (!ours(Uri.parse(url ?: ""))) return
                loaded = true
                if (!shown) {
                    shown = true
                    view.visibility = View.VISIBLE
                }
                if (incoming.isNotEmpty()) {
                    incoming.forEach { hand(it) }
                    incoming.clear()
                }
                later?.let {
                    later = null
                    finishSave(it.second, it.first, null, null)
                }
            }

            override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                root.removeView(view)
                view.destroy()
                web = null
                loaded = false
                shown = false
                recreate()
                return true
            }
        }
        view.webChromeClient = object : WebChromeClient() {
            override fun onShowFileChooser(view: WebView, callback: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
                choosing?.onReceiveValue(null)
                choosing = callback
                val types = params.acceptTypes.flatMap { it.split(',') }.map { it.trim() }.filter { it.contains('/') }
                val pick = Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).apply {
                    type = "*/*"
                    if (types.isNotEmpty()) putExtra(Intent.EXTRA_MIME_TYPES, types.distinct().toTypedArray())
                    putExtra(Intent.EXTRA_ALLOW_MULTIPLE, params.mode == FileChooserParams.MODE_OPEN_MULTIPLE)
                }
                return try {
                    chooser.launch(pick)
                    true
                } catch (_: ActivityNotFoundException) {
                    choosing = null
                    false
                }
            }
        }
        root.removeAllViews()
        root.addView(view, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        view.loadUrl("${address.origin}/desktop/enter?key=${Uri.encode(address.key)}")
    }

    private fun ours(uri: Uri): Boolean {
        val here = origin?.let { Uri.parse(it) } ?: return false
        return uri.scheme == "http" && uri.host == here.host && uri.port == here.port
    }

    private fun done(token: String, label: String) {
        web?.evaluateJavascript("window.__formsocialAndroidDone && window.__formsocialAndroidDone(${JSONObject.quote(token)}, ${JSONObject.quote(label)})", null)
    }

    private fun onOurs(token: String, action: () -> Unit) {
        runOnUiThread {
            val view = web
            if (view == null || !ours(Uri.parse(view.url ?: ""))) {
                done(token, "")
                return@runOnUiThread
            }
            action()
        }
    }

    inner class Bridge {
        @JavascriptInterface
        fun termuxState(token: String) = onOurs(token) {
            val installed = Termux.installed(this@MainActivity)
            done(token, JSONObject().put("installed", installed).put("permission", installed && Termux.permitted(this@MainActivity)).toString())
        }

        @JavascriptInterface
        fun termuxAllow(token: String) = onOurs(token) {
            asking?.let { done(it, "") }
            asking = token
            allow.launch(Termux.PERMISSION)
        }

        @JavascriptInterface
        fun termuxCheck(token: String) = onOurs(token) {
            Termux.probe(this@MainActivity) { state ->
                val found = state.found.map { it.program }
                done(token, JSONObject().put("ok", state.answered).put("found", JSONArray(found)).put("error", if (state.answered) "" else state.note).toString())
            }
        }

        @JavascriptInterface
        fun termuxRun(token: String, program: String) = onOurs(token) {
            val agent = Termux.AGENTS.firstOrNull { it.program == program }
            done(token, if (agent != null && Termux.start(this@MainActivity, agent.id)) "ok" else "")
        }

        @JavascriptInterface
        fun openAuth(token: String, url: String) = onOurs(token) {
            val target = Uri.parse(url)
            if (target.scheme != "https" || target.host.isNullOrEmpty()) {
                done(token, "")
                return@onOurs
            }
            val opened = runCatching { CustomTabsIntent.Builder().setShowTitle(true).build().launchUrl(this@MainActivity, target) }.isSuccess
                || runCatching { startActivity(Intent(Intent.ACTION_VIEW, target).addCategory(Intent.CATEGORY_BROWSABLE)) }.isSuccess
            done(token, if (opened) "ok" else "")
        }

        @JavascriptInterface
        fun saveText(token: String, name: String, mime: String, text: String) = onOurs(token) {
            if (text.length > MAX_TEXT) {
                done(token, "")
                return@onOurs
            }
            savingText?.let { done(it.first, "") }
            savingToken?.let { done(it, "") }
            saving = null
            savingToken = null
            savingText = token to text
            val ask = Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
                .setType(mime.ifBlank { "text/plain" })
                .putExtra(Intent.EXTRA_TITLE, name.replace(Regex("[\\\\/:*?\"<>|]"), "_").take(120).ifBlank { "FormSocial export.txt" })
            try {
                saver.launch(ask)
            } catch (_: ActivityNotFoundException) {
                savingText = null
                done(token, "")
            }
        }

        @JavascriptInterface
        fun saveUrl(token: String, path: String, name: String, mime: String) = onOurs(token) {
            val here = origin
            val url = if (here != null && path.startsWith("/") && !path.startsWith("//")) here + path else ""
            if (!ours(Uri.parse(url))) {
                done(token, "")
                return@onOurs
            }
            savingText?.let { done(it.first, "") }
            savingToken?.let { done(it, "") }
            savingText = null
            saving = url
            savingToken = token
            val type = mime.ifBlank { URLConnection.guessContentTypeFromName(name) ?: "application/octet-stream" }
            val title = name.replace(Regex("[\\\\/:*?\"<>|]"), "_").take(120).ifBlank { URLUtil.guessFileName(url, null, type) }
            val ask = Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
                .setType(type)
                .putExtra(Intent.EXTRA_TITLE, title)
            try {
                saver.launch(ask)
            } catch (_: ActivityNotFoundException) {
                saving = null
                savingToken = null
                done(token, "")
            }
        }
    }

    companion object {
        private const val INCOMING = "/__android/incoming/"
        private const val MAX_TEXT = 32 * 1024 * 1024
    }
}
