package app.arza.health

import android.content.Context
import androidx.core.content.edit
import androidx.health.connect.client.HealthConnectClient
import androidx.health.connect.client.permission.HealthPermission
import androidx.health.connect.client.records.ActiveCaloriesBurnedRecord
import androidx.health.connect.client.records.Record
import androidx.health.connect.client.records.RestingHeartRateRecord
import androidx.health.connect.client.records.SleepSessionRecord
import androidx.health.connect.client.records.StepsRecord
import androidx.health.connect.client.records.WeightRecord
import androidx.health.connect.client.request.AggregateGroupByPeriodRequest
import androidx.health.connect.client.request.ReadRecordsRequest
import androidx.health.connect.client.time.TimeRangeFilter
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.NetworkType
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import app.arza.ArzaApp
import app.arza.arza
import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import java.time.Period
import java.time.ZoneId
import java.util.concurrent.TimeUnit
import kotlin.math.roundToInt
import kotlin.reflect.KClass
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

object HealthSync {
    private val types: List<KClass<out Record>> =
        listOf(
            StepsRecord::class,
            SleepSessionRecord::class,
            WeightRecord::class,
            RestingHeartRateRecord::class,
            ActiveCaloriesBurnedRecord::class,
        )

    val permissions: Set<String> =
        types.map { HealthPermission.getReadPermission(it) }.toSet() + HealthPermission.PERMISSION_READ_HEALTH_DATA_IN_BACKGROUND

    private const val PREFS = "health"
    private const val WORK = "health-sync"
    private const val SOURCE = "Health Connect"

    fun isAvailable(context: Context): Boolean = HealthConnectClient.getSdkStatus(context) == HealthConnectClient.SDK_AVAILABLE

    fun enabled(context: Context) = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getBoolean("enabled", false)

    private fun lastSync(context: Context): Instant? =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getLong("last_sync", 0).takeIf { it > 0 }?.let(Instant::ofEpochMilli)

    suspend fun granted(context: Context): Set<String> =
        if (!isAvailable(context)) emptySet() else HealthConnectClient.getOrCreate(context).permissionController.getGrantedPermissions()

    fun canRead(granted: Set<String>) = types.any { HealthPermission.getReadPermission(it) in granted }

    fun turnOn(context: Context) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit { putBoolean("enabled", true) }
        val work =
            PeriodicWorkRequestBuilder<HealthWorker>(6, TimeUnit.HOURS)
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                .build()
        WorkManager.getInstance(context).enqueueUniquePeriodicWork(WORK, ExistingPeriodicWorkPolicy.UPDATE, work)
    }

    fun turnOff(context: Context) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit { clear() }
        WorkManager.getInstance(context).cancelUniqueWork(WORK)
    }

    suspend fun syncIfDue(app: ArzaApp) {
        if (!enabled(app) || !isAvailable(app)) return
        val last = lastSync(app)
        if (last != null && Duration.between(last, Instant.now()) < Duration.ofMinutes(30)) return
        runCatching { sync(app) }
    }

    suspend fun sync(app: ArzaApp): String {
        if (!isAvailable(app)) return "Health Connect is not installed"
        val client = HealthConnectClient.getOrCreate(app)
        val granted = client.permissionController.getGrantedPermissions()
        if (!canRead(granted)) return "Arza can't read Health Connect yet"
        fun has(t: KClass<out Record>) = HealthPermission.getReadPermission(t) in granted

        val zone = ZoneId.systemDefault()
        val now = Instant.now()
        val from = lastSync(app)?.minus(Duration.ofDays(2)) ?: now.minus(Duration.ofDays(30))
        val firstDay = from.atZone(zone).toLocalDate()
        val today = LocalDate.now(zone)
        val days = linkedMapOf<LocalDate, MutableMap<String, JsonPrimitive>>()
        for (d in generateSequence(firstDay) { it.plusDays(1) }.takeWhile { !it.isAfter(today) }) days[d] = mutableMapOf()

        val metrics = buildSet {
            if (has(StepsRecord::class)) add(StepsRecord.COUNT_TOTAL)
            if (has(ActiveCaloriesBurnedRecord::class)) add(ActiveCaloriesBurnedRecord.ACTIVE_CALORIES_TOTAL)
        }
        if (metrics.isNotEmpty()) {
            val byDay =
                client.aggregateGroupByPeriod(
                    AggregateGroupByPeriodRequest(
                        metrics,
                        TimeRangeFilter.between(firstDay.atStartOfDay(), today.plusDays(1).atStartOfDay()),
                        Period.ofDays(1),
                    )
                )
            for (b in byDay) {
                val day = days[b.startTime.toLocalDate()] ?: continue
                b.result[StepsRecord.COUNT_TOTAL]?.let { day["steps"] = JsonPrimitive(it) }
                b.result[ActiveCaloriesBurnedRecord.ACTIVE_CALORIES_TOTAL]?.inKilocalories?.let {
                    day["active_kcal"] = JsonPrimitive((it * 10).roundToInt() / 10.0)
                }
            }
        }
        if (has(SleepSessionRecord::class)) {
            val nights =
                readAll<SleepSessionRecord>(client, TimeRangeFilter.between(firstDay.minusDays(1).atStartOfDay(zone).toInstant(), now))
            for ((d, list) in nights.groupBy { it.endTime.atZone(zone).toLocalDate() }) {
                val day = days[d] ?: continue
                val minutes = list.sumOf { s ->
                    val awake =
                        s.stages
                            .filter {
                                it.stage == SleepSessionRecord.STAGE_TYPE_AWAKE || it.stage == SleepSessionRecord.STAGE_TYPE_OUT_OF_BED
                            }
                            .sumOf { Duration.between(it.startTime, it.endTime).toMinutes() }
                    Duration.between(s.startTime, s.endTime).toMinutes() - awake
                }
                day["sleep_minutes"] = JsonPrimitive(minutes.coerceAtLeast(0))
                day["sleep_start"] = JsonPrimitive(list.minOf { it.startTime }.toString())
                day["sleep_end"] = JsonPrimitive(list.maxOf { it.endTime }.toString())
            }
        }
        val range = TimeRangeFilter.between(firstDay.atStartOfDay(zone).toInstant(), now)
        if (has(RestingHeartRateRecord::class)) {
            for (r in readAll<RestingHeartRateRecord>(client, range).sortedBy { it.time }) {
                days[r.time.atZone(zone).toLocalDate()]?.set("resting_heart_rate", JsonPrimitive(r.beatsPerMinute))
            }
        }
        val weights = linkedMapOf<LocalDate, WeightRecord>()
        if (has(WeightRecord::class)) {
            for (w in readAll<WeightRecord>(client, range).sortedBy { it.time }) weights[w.time.atZone(zone).toLocalDate()] = w
        }

        val dayValues = days.filterValues { it.isNotEmpty() }.map { (d, v) -> d.toString() to JsonObject(v) }.toMap()
        val dayChanges = HealthPlan.plan(app.api.listAll("health_day"), dayValues)
        for (c in dayChanges) {
            if (c.id != null) app.api.updateEntity(c.id, properties = c.properties)
            else
                app.api.createEntity(
                    "health_day",
                    "Health ${c.date}",
                    properties = JsonObject(c.properties + ("source" to JsonPrimitive(SOURCE))),
                )
        }
        val weightValues =
            weights
                .map { (d, w) ->
                    d.toString() to JsonObject(mapOf("weight" to JsonPrimitive((w.weight.inKilograms * 100).roundToInt() / 100.0)))
                }
                .toMap()
        val weightChanges = HealthPlan.plan(if (weightValues.isEmpty()) emptyList() else app.api.listAll("measurement"), weightValues)
        for (c in weightChanges) {
            if (c.id != null) app.api.updateEntity(c.id, properties = c.properties)
            else {
                val at = weights.getValue(LocalDate.parse(c.date)).time.toString()
                val props = c.properties + mapOf("measured_at" to JsonPrimitive(at), "source" to JsonPrimitive(SOURCE))
                app.api.createEntity("measurement", "Measurements", properties = JsonObject(props))
            }
        }
        app.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit { putLong("last_sync", now.toEpochMilli()) }
        val updated = dayChanges.size + weightChanges.size
        return if (updated == 0) "Up to date" else "Updated $updated ${if (updated == 1) "day" else "days"}"
    }

    private suspend inline fun <reified T : Record> readAll(client: HealthConnectClient, range: TimeRangeFilter): List<T> {
        val out = mutableListOf<T>()
        var token: String? = null
        do {
            val page = client.readRecords(ReadRecordsRequest(T::class, range, pageToken = token))
            out += page.records
            token = page.pageToken
        } while (token != null && out.size < 5000)
        return out
    }
}

class HealthWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val app = applicationContext.arza
        if (!HealthSync.enabled(app) || !app.session.state.value.signedIn) return Result.success()
        return runCatching { HealthSync.sync(app) }
            .fold({ Result.success() }, { if (it is SecurityException || runAttemptCount >= 3) Result.success() else Result.retry() })
    }
}
