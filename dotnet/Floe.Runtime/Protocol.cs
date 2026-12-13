using System.Buffers.Binary;
using System.Text.Json;
using System.Text.Json.Serialization;

namespace Floe.Runtime;

/// <summary>The header of one frame. See docs/protocol.md; internal/protocol/protocol.go is the other half.</summary>
internal sealed class Header
{
    [JsonPropertyName("t")] public string Type { get; set; } = "";
    [JsonPropertyName("id")] public ulong Id { get; set; }
    [JsonPropertyName("method")] public string? Method { get; set; }
    [JsonPropertyName("path")] public string? Path { get; set; }
    [JsonPropertyName("status")] public int Status { get; set; }
    [JsonPropertyName("headers")] public Dictionary<string, string[]>? Headers { get; set; }
    [JsonPropertyName("name")] public string? Name { get; set; }
    [JsonPropertyName("code")] public string? Code { get; set; }
    [JsonPropertyName("message")] public string? Message { get; set; }
    [JsonPropertyName("protocol")] public int Protocol { get; set; }
    [JsonPropertyName("version")] public string? Version { get; set; }
}

internal static class Frames
{
    public const int Version = 1;
    private const int MaxHeader = 1 << 20;
    private const int MaxBody = 256 << 20;

    private static readonly JsonSerializerOptions Options = new() { DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingDefault };

    public static byte[] Encode(Header header, ReadOnlySpan<byte> body)
    {
        var head = JsonSerializer.SerializeToUtf8Bytes(header, Options);
        if (head.Length > MaxHeader || body.Length > MaxBody)
            throw new FloeException("too_large", "The request is too large to send to the backend.");
        var frame = new byte[8 + head.Length + body.Length];
        BinaryPrimitives.WriteUInt32LittleEndian(frame, (uint)head.Length);
        BinaryPrimitives.WriteUInt32LittleEndian(frame.AsSpan(4), (uint)body.Length);
        head.CopyTo(frame, 8);
        body.CopyTo(frame.AsSpan(8 + head.Length));
        return frame;
    }

    /// <summary>Returns null when the stream ends between frames.</summary>
    public static async Task<(Header Header, byte[] Body)?> ReadAsync(Stream stream, CancellationToken cancellationToken)
    {
        var sizes = new byte[8];
        var got = await stream.ReadAtLeastAsync(sizes, sizes.Length, throwOnEndOfStream: false, cancellationToken).ConfigureAwait(false);
        if (got == 0) return null;
        if (got < sizes.Length) throw new EndOfStreamException();
        var headLength = BinaryPrimitives.ReadUInt32LittleEndian(sizes);
        var bodyLength = BinaryPrimitives.ReadUInt32LittleEndian(sizes.AsSpan(4));
        if (headLength == 0 || headLength > MaxHeader || bodyLength > MaxBody)
            throw new InvalidDataException("The backend sent something that is not a floe frame. Is something in it writing to standard output?");
        var head = new byte[headLength];
        await stream.ReadExactlyAsync(head, cancellationToken).ConfigureAwait(false);
        var body = new byte[bodyLength];
        await stream.ReadExactlyAsync(body, cancellationToken).ConfigureAwait(false);
        var header = JsonSerializer.Deserialize<Header>(head, Options) ?? throw new InvalidDataException("Empty frame header.");
        return (header, body);
    }
}
