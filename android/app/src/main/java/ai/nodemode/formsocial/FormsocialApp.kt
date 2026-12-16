package ai.nodemode.formsocial

import android.app.Application

class FormsocialApp : Application() {
    val engine: Engine by lazy { Engine(this) }
}
