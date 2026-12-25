/**
 * Where the backend is. The Go server hands out the built pages itself, so the
 * page's own address is right; the Vite dev server needs the default port.
 */
export function backendOf(url: URL): { host: string; port: number } {
  const given = parseInt(url.searchParams.get('port') ?? '', 10);
  const own = import.meta.env.DEV ? 8080 : Number(url.port) || 80;
  return {
    host: url.searchParams.get('host') || url.hostname || 'localhost',
    port: Number.isNaN(given) ? own : given,
  };
}
