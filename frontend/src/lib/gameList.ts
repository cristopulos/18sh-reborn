// gameList.ts - private WebSocket client for the saved-games list request.
//
// Deliberately isolated from ./stores: the global connectionStatus/errorMessage
// stores must only ever reflect the dashboard client in +page.svelte. This
// client reports exclusively through its onUpdate callback.

export type ListStatus = 'connecting' | 'connected' | 'disconnected' | 'error';

export type ListUpdateHandler = (games: string[], status: ListStatus) => void;

export class GameListClient {
  private ws: WebSocket | null = null;
  private url: string;
  private reconnectInterval: number = 3000;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private destroyed: boolean = false;
  private games: string[] = [];
  private status: ListStatus = 'connecting';
  private onUpdate: ListUpdateHandler;

  constructor(host: string = 'localhost', port: number = 8080, onUpdate: ListUpdateHandler) {
    this.url = `ws://${host}:${port}/ws?game=${encodeURIComponent('_list')}`;
    this.onUpdate = onUpdate;
  }

  connect(): void {
    if (this.destroyed) return;
    // A live or pending socket already serves the list request; opening a
    // second one would double the list_games traffic per selector mount.
    if (
      this.ws &&
      (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)
    ) {
      return;
    }
    this.setStatus('connecting');
    try {
      this.ws = new WebSocket(this.url);
    } catch {
      this.setStatus('error');
      this.scheduleReconnect();
      return;
    }

    this.ws.onopen = () => {
      this.setStatus('connected');
      this.ws?.send(JSON.stringify({ type: 'list_games', payload: null }));
    };

    this.ws.onmessage = (event) => {
      try {
        const message = JSON.parse(event.data);
        if (message.type === 'games_list' && Array.isArray(message.payload)) {
          this.games = message.payload;
          this.emit();
        }
      } catch {
        // Not JSON — the list socket only cares about games_list frames.
      }
    };

    this.ws.onclose = () => {
      this.setStatus('disconnected');
      this.scheduleReconnect();
    };

    this.ws.onerror = () => {
      this.setStatus('error');
    };
  }

  private setStatus(status: ListStatus): void {
    if (this.destroyed) return;
    this.status = status;
    this.emit();
  }

  private emit(): void {
    if (this.destroyed) return;
    this.onUpdate(this.games, this.status);
  }

  private scheduleReconnect(): void {
    if (this.destroyed || this.reconnectTimer) return;
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      this.connect();
    }, this.reconnectInterval);
  }

  destroy(): void {
    this.destroyed = true;
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    if (this.ws) {
      // Detach handlers before close so no onclose can arm a reconnect
      // behind our back after the component is gone.
      this.ws.onopen = null;
      this.ws.onmessage = null;
      this.ws.onclose = null;
      this.ws.onerror = null;
      this.ws.close();
      this.ws = null;
    }
  }
}
