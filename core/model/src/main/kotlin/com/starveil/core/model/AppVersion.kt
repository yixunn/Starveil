package com.starveil.core.model

/**
 * 在线更新：后端下发的最新版本。
 *
 * [code] 为 0 表示后台没配版本信息，客户端直接跳过检查——
 * 老后端没有这个配置，不能因为它缺失就弹"有新版本"。
 */
data class AppVersion(
    val code: Int = 0,
    val name: String = "",
    val url: String = "",
    /** 安装包 SHA-256（64 位十六进制）；缺失或格式非法时不得下载/安装更新。 */
    val sha256: String = "",
    val force: Boolean = false,
    val changelog: String = "",
) {
    /** 更新包摘要必须是完整 SHA-256；缺摘要的旧后端不能触发 fail-open 下载。 */
    fun hasValidSha256(): Boolean {
        val normalized = sha256.trim()
        return normalized.length == SHA256_HEX_LENGTH &&
            normalized.all { it in '0'..'9' || it in 'a'..'f' || it in 'A'..'F' }
    }

    /** 是否比当前安装的版本新，且带有可校验的完整摘要。 */
    fun isNewerThan(currentCode: Int): Boolean =
        code > currentCode && code > 0 && hasValidSha256()

    private companion object {
        const val SHA256_HEX_LENGTH = 64
    }
}
