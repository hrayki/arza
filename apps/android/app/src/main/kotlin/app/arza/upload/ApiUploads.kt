package app.arza.upload

import app.arza.data.Api
import app.arza.data.StartUploadRequest
import app.arza.data.Unreadable
import app.arza.data.Uploaded
import java.io.IOException
import java.io.InputStream
import okhttp3.MediaType
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody
import okio.BufferedSink

private const val STEP = 64 * 1024

class ApiUploads(private val api: Api) : UploadServer {
    override suspend fun start(file: Sending): Sending {
        val started = api.startUpload(StartUploadRequest(name = file.name, size = file.size, folderId = file.folder, mime = file.mime))
        return file.copy(upload = started.id, partSize = started.chunkSize.toLong(), partsSent = 0)
    }

    override suspend fun part(file: Sending, number: Int, size: Long, open: () -> InputStream, progress: (Long) -> Unit) =
        api.putPart(checkNotNull(file.upload), number, Part(size, open, progress))

    override suspend fun finish(file: Sending): Uploaded = api.finishUpload(checkNotNull(file.upload))
}

private class Part(private val size: Long, private val open: () -> InputStream, private val progress: (Long) -> Unit) : RequestBody() {
    override fun contentType(): MediaType = "application/octet-stream".toMediaType()

    override fun contentLength(): Long = size

    override fun writeTo(sink: BufferedSink) {
        open().use { input ->
            val step = ByteArray(STEP)
            var sent = 0L
            while (sent < size) {
                val read =
                    try {
                        input.read(step, 0, minOf(STEP.toLong(), size - sent).toInt())
                    } catch (e: IOException) {
                        throw Unreadable("This phone couldn't read it", e)
                    }
                if (read < 0) throw Unreadable("It changed while it was being sent")
                sink.write(step, 0, read)
                sent += read
                progress(sent)
            }
        }
    }
}
