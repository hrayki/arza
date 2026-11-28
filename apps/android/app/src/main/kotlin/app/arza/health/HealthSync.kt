package app.arza.health

import android.content.Context
import androidx.health.connect.client.HealthConnectClient
import androidx.health.connect.client.permission.HealthPermission
import androidx.health.connect.client.records.SleepSessionRecord
import androidx.health.connect.client.records.StepsRecord
import androidx.health.connect.client.records.WeightRecord
import androidx.health.connect.client.request.AggregateRequest
import androidx.health.connect.client.request.ReadRecordsRequest
import androidx.health.connect.client.time.TimeRangeFilter
import app.arza.data.Api
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

object HealthSync {
    val permissions =
        setOf(
            HealthPermission.getReadPermission(StepsRecord::class),
            HealthPermission.getReadPermission(SleepSessionRecord::class),
            HealthPermission.getReadPermission(WeightRecord::class),
        )

    fun isAvailable(context: Context): Boolean = HealthConnectClient.getSdkStatus(context) == HealthConnectClient.SDK_AVAILABLE

    suspend fun syncToday(context: Context, api: Api): String {
        if (!isAvailable(context)) return "Health Connect is not installed"
        val client = HealthConnectClient.getOrCreate(context)
        val granted = client.permissionController.getGrantedPermissions()
        if (!granted.containsAll(permissions)) return "Grant Health Connect permissions first"

        val zone = ZoneId.systemDefault()
        val today = LocalDate.now(zone)
        val start = today.atStartOfDay(zone).toInstant()
        val end = Instant.now()

        val agg = client.aggregate(AggregateRequest(setOf(StepsRecord.COUNT_TOTAL), TimeRangeFilter.between(start, end)))
        val steps = agg[StepsRecord.COUNT_TOTAL] ?: 0L

        val sleep =
            client
                .readRecords(ReadRecordsRequest(SleepSessionRecord::class, TimeRangeFilter.between(start.minusSeconds(43200), end)))
                .records
                .sumOf { (it.endTime.epochSecond - it.startTime.epochSecond) / 60 }

        api.createEntity(
            type = "health_day",
            title = "Health $today",
            properties =
                buildJsonObject {
                    put("date", today.toString())
                    put("steps", steps)
                    put("sleep_minutes", sleep)
                    put("source", "Health Connect")
                },
        )
        return "Synced $steps steps and ${sleep}m sleep"
    }
}
