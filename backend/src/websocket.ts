// websocket.ts - WebSocket server for broadcasting game state

import { WebSocketServer, WebSocket } from 'ws';
import { GameStateManager } from './game-state';
import { SerializableGameState, WebSocketMessage } from './types';

interface ConnectedClient {
  ws: WebSocket;
  gameName: string;
}

export class GameWebSocketServer {
  private wss: WebSocketServer;
  private clients: Map<WebSocket, ConnectedClient> = new Map();
  private gameStates: Map<string, GameStateManager> = new Map();

  constructor(port: number = 8080) {
    this.wss = new WebSocketServer({ port });
    this.setupServer();
    console.log(`WebSocket server started on port ${port}`);
  }

  private setupServer(): void {
    this.wss.on('connection', (ws: WebSocket, req) => {
      // Parse game name from URL query params
      const url = new URL(req.url || '/', `http://${req.headers.host}`);
      const gameName = url.searchParams.get('game') || 'default';

      console.log(`Client connected to game: ${gameName}`);
      
      this.clients.set(ws, { ws, gameName });

      // Send current state if available
      const gameState = this.gameStates.get(gameName);
      if (gameState) {
        this.sendState(ws, gameState.getStateCopy());
      } else {
        this.sendError(ws, `Game '${gameName}' not found or not started`);
      }

      ws.on('close', () => {
        console.log(`Client disconnected from game: ${gameName}`);
        this.clients.delete(ws);
      });

      ws.on('error', (err) => {
        console.error('WebSocket error:', err);
        this.clients.delete(ws);
      });

      // Send connected confirmation
      this.sendMessage(ws, {
        type: 'connected',
        payload: `Connected to game: ${gameName}`,
      });
    });
  }

  registerGame(gameName: string, gameState: GameStateManager): void {
    this.gameStates.set(gameName, gameState);
    // Broadcast to any existing clients waiting for this game
    this.broadcastState(gameName);
  }

  broadcastState(gameName: string): void {
    const gameState = this.gameStates.get(gameName);
    if (!gameState) return;

    const state = gameState.getStateCopy();
    
    for (const [ws, client] of this.clients) {
      if (client.gameName === gameName && ws.readyState === WebSocket.OPEN) {
        this.sendState(ws, state);
      }
    }
  }

  broadcastToAll(): void {
    for (const [gameName, gameState] of this.gameStates) {
      this.broadcastState(gameName);
    }
  }

  private sendState(ws: WebSocket, state: SerializableGameState): void {
    this.sendMessage(ws, {
      type: 'state',
      payload: state,
    });
  }

  private sendError(ws: WebSocket, message: string): void {
    this.sendMessage(ws, {
      type: 'error',
      payload: message,
    });
  }

  private sendMessage(ws: WebSocket, message: WebSocketMessage): void {
    if (ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(message));
    }
  }

  close(): void {
    this.wss.close();
  }
}
