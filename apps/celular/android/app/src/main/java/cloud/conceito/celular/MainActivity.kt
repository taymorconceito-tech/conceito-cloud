package cloud.conceito.celular

import android.os.Bundle
import com.getcapacitor.BridgeActivity

class MainActivity : BridgeActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        registerPlugin(ConceitoPlugin::class.java)
        super.onCreate(savedInstanceState)
    }
}
