// websocket.ts - WebSocket client for connecting to backend

import { gameState, connectionStatus, errorMessage, gamesList } from './stores';
import type { WebSocketMessage, GameState } from './types';

export class GameWebSocketClient {
  private ws: WebSocket | null = null;
  private url: string;
  private reconnectInterval: number = 3000;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private messageQueue: string[] = [];

  constructor(host: string = 'localhost', port: number = 8080, gameName: string = 'default') {
    this.url = `ws://${host}:${port}/ws?game=${encodeURIComponent(gameName)}`;
  }

  connect(): void {
    connectionStatus.set('connecting');
    errorMessage.set('');

    try {
      this.ws = new WebSocket(this.url);

      this.ws.onopen = () => {
        console.log('WebSocket connected');
        connectionStatus.set('connected');
        errorMessage.set('');
        // Process any queued messages
        while (this.messageQueue.length > 0) {
          const msg = this.messageQueue.shift();
          if (msg) this.send(msg);
        }
      };

      this.ws.onmessage = (event) => {
        console.log('[WS] Received message:', event.data);
        try {
          const message: WebSocketMessage = JSON.parse(event.data);
          console.log('[WS] Parsed message type:', message.type);
          this.handleMessage(message);
        } catch (err) {
          console.error('Failed to parse message:', err);
        }
      };

      this.ws.onclose = (event) => {
        console.log('WebSocket disconnected:', event.code, event.reason);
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
        break;
      case 'games_list':
        gamesList.set(message.payload as string[]);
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
    if (this.reconnectTimer) return;

    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      console.log('Attempting to reconnect...');
      this.connect();
    }, this.reconnectInterval);
  }

  disconnect(): void {
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }

    if (this.ws) {
      this.ws.close();
      this.ws = null;
    }
  }

  forceReconnect(): void {
    console.log('Force reconnecting...');
    this.disconnect();
    setTimeout(() => this.connect(), 100);
  }

  send(message: string): void {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(message);
    } else {
      this.messageQueue.push(message);
    }
  }

  requestGamesList(): void {
    this.send(JSON.stringify({ type: 'list_games', payload: null }));
  }
}
