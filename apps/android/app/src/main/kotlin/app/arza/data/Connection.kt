package app.arza.data

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

object Connection {
    private val _online = MutableStateFlow(true)
    val online: StateFlow<Boolean> = _online.asStateFlow()
    private val _metered = MutableStateFlow(false)
    val metered: StateFlow<Boolean> = _metered.asStateFlow()

    private val _reached = MutableStateFlow(true)
    val reached: StateFlow<Boolean> = _reached.asStateFlow()

    fun reached(answered: Boolean) {
        _reached.value = answered
    }

    fun watch(context: Context) {
        val networks = context.getSystemService(ConnectivityManager::class.java)
        _online.value = networks.activeNetwork != null
        networks.registerDefaultNetworkCallback(
            object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: Network) {
                    _online.value = true
                }

                override fun onCapabilitiesChanged(network: Network, can: NetworkCapabilities) {
                    _metered.value = !can.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)
                }

                override fun onLost(network: Network) {
                    _online.value = false
                }
            }
        )
    }
}
