// database.ts - JSON file persistence layer

import * as path from 'path';
import * as fs from 'fs';
import { GameState, SerializableGameState, serializeGameState, deserializeGameState } from './types';

const DATA_DIR = path.join(__dirname, '..', 'data');

// Ensure data directory exists
if (!fs.existsSync(DATA_DIR)) {
  fs.mkdirSync(DATA_DIR, { recursive: true });
}

interface SavedGame {
  gameName: string;
  state: SerializableGameState;
  updatedAt: number;
}

export class GameDatabase {
  private gameName: string;
  private filePath: string;

  constructor(gameName: string) {
    this.gameName = gameName;
    this.filePath = path.join(DATA_DIR, `${gameName}.json`);
  }

  save(state: GameState): void {
    const savedGame: SavedGame = {
      gameName: this.gameName,
      state: serializeGameState(state),
      updatedAt: Date.now(),
    };
    fs.writeFileSync(this.filePath, JSON.stringify(savedGame, null, 2));
  }

  load(): SerializableGameState | null {
    if (!fs.existsSync(this.filePath)) {
      return null;
    }
    
    try {
      const content = fs.readFileSync(this.filePath, 'utf-8');
      const savedGame: SavedGame = JSON.parse(content);
      return savedGame.state;
    } catch (err) {
      console.error('Failed to load game:', err);
      return null;
    }
  }

  delete(): void {
    if (fs.existsSync(this.filePath)) {
      fs.unlinkSync(this.filePath);
    }
  }

  close(): void {
    // No-op for file-based storage
  }

  static listGames(): string[] {
    if (!fs.existsSync(DATA_DIR)) {
      return [];
    }
    
    const files = fs.readdirSync(DATA_DIR);
    return files
      .filter(f => f.endsWith('.json'))
      .map(f => f.replace('.json', ''));
  }
}
