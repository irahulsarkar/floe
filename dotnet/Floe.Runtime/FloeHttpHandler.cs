using System.Net;

namespace Floe.Runtime;

/// <summary>Sends HttpClient requests to the backend's HTTP handler over the pipe, so an existing REST API is reused unchanged.</summary>
public sealed class FloeHttpHandler(FloeBackend backend) : HttpMessageHandler
{
    protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        var uri = request.RequestUri ?? throw new InvalidOperationException("The request has no address.");
        var headers = new Dictionary<string, string[]>(StringComparer.OrdinalIgnoreCase);
        foreach (var header in request.Headers) headers[header.Key] = header.Value.ToArray();
        var body = Array.Empty<byte>();
        if (request.Content is not null)
        {
            body = await request.Content.ReadAsByteArrayAsync(cancellationToken).ConfigureAwait(false);
            foreach (var header in request.Content.Headers) headers[header.Key] = header.Value.ToArray();
        }

        var (status, replyHeaders, data) = await backend.SendHttpAsync(request.Method.Method, uri.PathAndQuery, headers, body, cancellationToken).ConfigureAwait(false);

        var response = new HttpResponseMessage((HttpStatusCode)status) { RequestMessage = request, Content = new ByteArrayContent(data) };
        foreach (var (name, values) in replyHeaders)
            if (!response.Headers.TryAddWithoutValidation(name, values))
                response.Content.Headers.TryAddWithoutValidation(name, values);
        return response;
    }
}
