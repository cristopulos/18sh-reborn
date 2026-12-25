// websocket.ts - WebSocket client for connecting to backend

import { gameState, connectionStatus, errorMessage, joinInfo } from './stores';
import type { WebSocketMessage, GameState, JoinInfo, MapPayload, Routes } from './types';

export class GameWebSocketClient {
  private ws: WebSocket | null = null;
  private url: string;
  private reconnectInterval: number = 3000;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private messageQueue: string[] = [];
  private disposed: boolean = false;
  private mapOpen: boolean = false;

  /**
   * An empty game name follows whichever game is open in the TUI. With `onMap` the client also opens the game's map, on every (re)connect.
   */
  constructor(
    host: string = 'localhost',
    port: number = 8080,
    gameName: string = 'default',
    private onMap?: (payload: MapPayload | null, error: string) => void,
    private onRoutes?: (routes: Routes) => void
  ) {
    this.url = `ws://${host}:${port}/ws${gameName ? `?game=${encodeURIComponent(gameName)}` : ''}`;
  }

  connect(): void {
    // Never open a socket on a disposed client (prevents zombie reconnects
    // after disconnect/destroy).
    if (this.disposed) return;

    // Reconnect paths are mutually exclusive: at most one pending timer and
    // one live socket at a time.
    if (this.ws) {
      if (
        this.ws.readyState === WebSocket.OPEN ||
        this.ws.readyState === WebSocket.CONNECTING
      ) {
        return; // already have a live/pending socket
      }
      // Stale socket (CLOSING/CLOSED): detach handlers and replace it.
      this.detachSocketHandlers();
      this.ws.close();
      this.ws = null;
    }

    connectionStatus.set('connecting');
    errorMessage.set('');

    try {
      this.ws = new WebSocket(this.url);

      this.ws.onopen = () => {
        console.debug('WebSocket connected');
        connectionStatus.set('connected');
        errorMessage.set('');
        this.mapOpen = false;
        if (this.onMap) this.send(JSON.stringify({ type: 'map_open' }));
        // Process any queued messages
        while (this.messageQueue.length > 0) {
          const msg = this.messageQueue.shift();
          if (msg) this.send(msg);
        }
      };

      this.ws.onmessage = (event) => {
        try {
          const message: WebSocketMessage = JSON.parse(event.data);
          this.handleMessage(message);
        } catch (err) {
          console.error('Failed to parse message:', err);
        }
      };

      this.ws.onclose = (event) => {
        // A deliberate disconnect() detaches this handler before closing,
        // so any onclose that still fires must be an unexpected drop.
        if (this.disposed) return;
        console.debug('WebSocket disconnected:', event.code, event.reason);
        connectionStatus.set('disconnected');
        this.scheduleReconnect();
      };

      this.ws.onerror = (err) => {
        console.error('WebSocket error:', err);
        connectionStatus.set('error');
        errorMessage.set('Connection error. Retrying...');
      };
    } catch (err) {
      console.error('Failed to create WebSocket:', err);
      connectionStatus.set('error');
      errorMessage.set('Failed to connect. Retrying...');
      this.scheduleReconnect();
    }
  }

  private handleMessage(message: WebSocketMessage): void {
    switch (message.type) {
      case 'state':
        gameState.set(message.payload as GameState);
        // The map could not be opened before the game was first saved.
        if (this.onMap && !this.mapOpen) this.send(JSON.stringify({ type: 'map_open' }));
        break;
      case 'map':
        if ((message.payload as MapPayload).def) this.mapOpen = true;
        this.onMap?.(message.payload as MapPayload, '');
        break;
      case 'map_error':
        this.onMap?.(null, message.payload as string);
        break;
      case 'routes':
        this.onRoutes?.(message.payload as Routes);
        break;
      case 'join':
        joinInfo.set(message.payload as JoinInfo);
        break;
      case 'connected':
        console.log('Server:', message.payload);
        break;
      case 'error':
        console.error('Server error:', message.payload);
        errorMessage.set(message.payload as string);
        break;
    }
  }

  private scheduleReconnect(): void {
    if (this.disposed) return;
    if (this.reconnectTimer) return;

    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      console.debug('Attempting to reconnect...');
      this.connect();
    }, this.reconnectInterval);
  }

  private detachSocketHandlers(): void {
    if (!this.ws) return;
    // Null out handlers BEFORE close() so the socket's onclose cannot fire
    // and arm a reconnect timer behind our back.
    this.ws.onopen = null;
    this.ws.onmessage = null;
    this.ws.onclose = null;
    this.ws.onerror = null;
  }

  disconnect(): void {
    this.disposed = true;

    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }

    if (this.ws) {
      this.detachSocketHandlers();
      this.ws.close();
      this.ws = null;
    }
  }

  forceReconnect(): void {
    console.log('Force reconnecting...');
    this.disconnect();
    // disconnect() marks the client disposed so no onclose-driven reconnect
    // can race us; re-arm for the deliberate reconnect below. Reuse
    // reconnectTimer so only one pending reconnect can exist at a time.
    this.disposed = false;
    if (this.reconnectTimer) return;
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      this.connect();
    }, 100);
  }

  send(message: string): void {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(message);
    } else {
      this.messageQueue.push(message);
    }
  }
}
