// tui.ts - Improved Terminal UI with side-by-side layout

import * as termkit from 'terminal-kit';
import { GameStateManager } from './game-state';
import { CommandParser } from './commands';
import { GameDatabase } from './database';
import { GameWebSocketServer } from './websocket';
import { Player, Company } from './types';

const term = termkit.terminal;

interface Layout {
  headerRow: number;
  statePanelStart: number;
  statePanelHeight: number;
  bankRow: number;
  messageAreaStart: number;
  messageAreaHeight: number;
  inputRow: number;
  statusRow: number;
  width: number;
}

interface Message {
  text: string;
  type: 'command' | 'success' | 'error' | 'info';
  timestamp: number;
}

export class TUI {
  private gameState: GameStateManager;
  private commandParser: CommandParser;
  private db: GameDatabase;
  private wsServer: GameWebSocketServer;
  private inputBuffer: string = '';
  private messages: Message[] = [];
  private maxMessages: number = 50;
  private layout: Layout;
  private isRunning: boolean = false;

  constructor(gameName: string, wsPort: number = 8080) {
    this.db = new GameDatabase(gameName);
    const existingState = this.db.load();

    this.gameState = new GameStateManager(gameName, !!existingState);
    if (existingState) {
      this.gameState.importState(existingState);
    }

    this.commandParser = new CommandParser(this.gameState);
    this.wsServer = new GameWebSocketServer(wsPort);
    this.wsServer.registerGame(gameName, this.gameState);

    this.layout = this.calculateLayout();
  }

  async start(): Promise<void> {
    this.isRunning = true;
    
    // Clear and draw initial layout
    this.drawFullLayout();
    
    // Display welcome message
    this.appendMessage('Welcome to 18SH! Type "help" for commands, "quit" to exit.', 'info');
    this.appendMessage(`WebSocket: ws://localhost:8080?game=${this.gameState.getState().gameName}`, 'info');

    // Setup input handling
    this.setupInput();

    // Handle resize
    term.on('resize', () => {
      this.layout = this.calculateLayout();
      this.drawFullLayout();
    });
  }

  private calculateLayout(): Layout {
    const height = term.height || 24;
    const width = term.width || 80;

    // Minimum requirements
    const minHeight = 15;
    const actualHeight = Math.max(height, minHeight);

    // Calculate rows from bottom up to ensure no overlap
    const statusRow = actualHeight;
    const inputRow = actualHeight - 1;
    const messageAreaHeight = Math.max(3, actualHeight - 14); // Reserve space for header, panels, bank, input, status
    const messageAreaStart = inputRow - messageAreaHeight - 1;
    const bankRow = messageAreaStart - 2;
    const statePanelHeight = 8; // Fixed height for state panels
    const statePanelStart = 2;
    const headerRow = 1;

    return {
      headerRow,
      statePanelStart,
      statePanelHeight,
      bankRow,
      messageAreaStart,
      messageAreaHeight,
      inputRow,
      statusRow,
      width,
    };
  }

  private drawFullLayout(): void {
    term.clear();

    this.drawHeader();
    this.drawStatePanels();
    this.drawBankStatus();
    this.drawMessageArea();
    this.drawInputArea();
    this.drawStatusBar();
  }

  private drawHeader(): void {
    const state = this.gameState.getState();
    term.moveTo(1, this.layout.headerRow);
    term.bgBlue(' '.repeat(this.layout.width)); // Clear line
    term.moveTo(1, this.layout.headerRow);
    term.white.bold(' 18SH ');
    term(' ');
    term.bold(state.gameName);
    const padding = Math.max(0, this.layout.width - state.gameName.length - 20);
    term(' '.repeat(padding));
    term.bold(`${state.round}${state.roundNumber}`);
  }

  private drawStatePanels(): void {
    const state = this.gameState.getState();
    const halfWidth = Math.floor(this.layout.width / 2) - 2;

    // Draw headers
    term.moveTo(1, this.layout.statePanelStart);
    term.bold.underline('PLAYERS');
    term.moveTo(halfWidth + 3, this.layout.statePanelStart);
    term.bold.underline('COMPANIES');

    // Draw separator line
    const sepX = halfWidth + 2;
    for (let row = this.layout.statePanelStart; row < this.layout.statePanelStart + this.layout.statePanelHeight; row++) {
      term.moveTo(sepX, row);
      term.dim('│');
    }

    // Draw players (left side)
    let playerRow = this.layout.statePanelStart + 1;
    const players = Array.from(state.players.values());
    const playerValues = this.gameState.getPlayerValues();
    const playerValueMap = new Map(playerValues.map(pv => [pv.name, pv]));

    for (let i = 0; i < this.layout.statePanelHeight - 1 && i < players.length; i++) {
      const player = players[i];
      const value = playerValueMap.get(player.name);
      term.moveTo(1, playerRow + i);
      
      const name = player.name.padEnd(8).slice(0, 8);
      const cash = `$${player.cash.toString().padStart(4)}`;
      const income = player.income > 0 ? ` +$${player.income}` : '     ';
      const net = value ? `=$${value.total}` : '';
      
      term(`${name} ${cash}${income}${net}`.slice(0, halfWidth));
    }

    // Fill empty player rows
    for (let i = players.length; i < this.layout.statePanelHeight - 1; i++) {
      term.moveTo(1, playerRow + i);
      term(' '.repeat(halfWidth));
    }

    // Draw companies (right side)
    let companyRow = this.layout.statePanelStart + 1;
    const companies = Array.from(state.companies.values());

    for (let i = 0; i < this.layout.statePanelHeight - 1 && i < companies.length; i++) {
      const company = companies[i];
      term.moveTo(sepX + 2, companyRow + i);
      
      const name = company.name.padEnd(6).slice(0, 6);
      const price = company.value > 0 ? `$${company.value}` : '-';
      const treasury = `$${company.cash}`;
      const shares = this.getSharesInPlay(company.name);
      const shareInfo = `${shares}/${company.shareSize}`;
      
      const line = `${name} ${price.padStart(4)} ${treasury.padStart(5)} ${shareInfo}`;
      term(line.slice(0, halfWidth));
    }

    // Fill empty company rows
    for (let i = companies.length; i < this.layout.statePanelHeight - 1; i++) {
      term.moveTo(sepX + 2, companyRow + i);
      term(' '.repeat(halfWidth));
    }
  }

  private getSharesInPlay(companyName: string): number {
    const state = this.gameState.getState();
    return state.shares
      .filter(s => s.company === companyName && s.count > 0)
      .reduce((sum, s) => sum + s.count, 0);
  }

  private drawBankStatus(): void {
    const state = this.gameState.getState();
    const bank = this.gameState.getBankRemaining();
    
    term.moveTo(1, this.layout.bankRow);
    term(' '.repeat(this.layout.width)); // Clear line
    term.moveTo(1, this.layout.bankRow);
    
    if (bank > 0) {
      term.bold(`BANK: ${state.currency}${bank.toLocaleString()}`);
    } else {
      term.dim('Bank size not set. Use "banksize <amount>" to set.');
    }
  }

  private drawMessageArea(): void {
    // Draw border
    term.moveTo(1, this.layout.messageAreaStart - 1);
    term.dim('─'.repeat(this.layout.width));

    // Draw visible messages (clears area first)
    this.redrawMessagesOnly();
  }

  private appendMessage(text: string, type: Message['type']): void {
    // Handle multi-line messages - limit to first 5 lines
    const lines = text.split('\n').slice(0, 5);
    for (const line of lines) {
      const trimmed = line.trim();
      if (trimmed && trimmed.length > 0) {
        this.messages.push({
          text: trimmed,
          type,
          timestamp: Date.now(),
        });
      }
    }

    // Trim old messages - keep only what fits plus buffer
    const maxToKeep = Math.max(this.layout.messageAreaHeight + 5, this.maxMessages);
    if (this.messages.length > maxToKeep) {
      this.messages = this.messages.slice(-maxToKeep);
    }

    // Redraw only the message area (not full screen)
    this.redrawMessagesOnly();
  }

  private redrawMessagesOnly(): void {
    const visibleMessages = this.messages.slice(-this.layout.messageAreaHeight);
    const maxTextWidth = this.layout.width - 1;
    
    for (let i = 0; i < this.layout.messageAreaHeight; i++) {
      term.moveTo(1, this.layout.messageAreaStart + i);
      term(' '.repeat(this.layout.width));
      
      if (i < visibleMessages.length) {
        const msg = visibleMessages[i];
        const text = msg.text.slice(0, maxTextWidth);
        
        term.moveTo(1, this.layout.messageAreaStart + i);
        
        switch (msg.type) {
          case 'command':
            term.dim('> ' + text);
            break;
          case 'success':
            term.green(text);
            break;
          case 'error':
            term.red(text);
            break;
          case 'info':
            term.cyan(text);
            break;
        }
      }
    }
    
    // Restore cursor to input area
    this.drawInputArea();
  }

  private drawInputArea(): void {
    term.moveTo(1, this.layout.inputRow);
    const inputText = '> ' + this.inputBuffer;
    term(inputText);
    // Clear rest of line
    const restWidth = this.layout.width - inputText.length;
    if (restWidth > 0) {
      term(' '.repeat(restWidth));
    }
    // Position cursor at end of input
    term.moveTo(inputText.length + 1, this.layout.inputRow);
  }

  private drawStatusBar(): void {
    const state = this.gameState.getState();
    const width = Math.min(this.layout.width, 200);
    
    term.moveTo(1, this.layout.statusRow);
    term.bgBlack(' '.repeat(width));
    
    term.moveTo(1, this.layout.statusRow);
    term.brightWhite(` ${state.round}${state.roundNumber} `);
    
    const bank = this.gameState.getBankRemaining();
    if (bank > 0) {
      term.brightWhite(` | Bank: ${state.currency}${bank} `);
    }
    
    const playerCount = state.players.size;
    const companyCount = state.companies.size;
    term.brightWhite(` | ${playerCount}P ${companyCount}C `);
    
    term.brightWhite(` | Rounding: ${state.roundingMethod} `);
  }

  private setupInput(): void {
    term.grabInput(true);

    term.on('key', (name: string) => {
      if (!this.isRunning) return;

      switch (name) {
        case 'CTRL_C':
        case 'ESCAPE':
          this.quit();
          break;
        case 'ENTER':
          this.executeCommand();
          break;
        case 'BACKSPACE':
          if (this.inputBuffer.length > 0) {
            this.inputBuffer = this.inputBuffer.slice(0, -1);
            this.drawInputArea();
          }
          break;
        case 'UP':
          // Could implement command history here
          break;
        default:
          if (name.length === 1) {
            this.inputBuffer += name;
            this.drawInputArea();
          }
      }
    });
  }

  private executeCommand(): void {
    const command = this.inputBuffer.trim();
    this.inputBuffer = '';

    if (!command) {
      this.drawInputArea();
      return;
    }

    // Show command in message area (this also redraws input area)
    this.appendMessage(command, 'command');

    const result = this.commandParser.parse(command);

    if (result.message === 'QUIT') {
      this.quit();
      return;
    }

    if (result.success) {
      if (result.stateChanged) {
        // Save to database
        this.db.save(this.gameState.getState());
        // Broadcast to WebSocket clients
        this.wsServer.broadcastState(this.gameState.getState().gameName);
        // Update state panels and status bar
        this.drawStatePanels();
        this.drawBankStatus();
        this.drawStatusBar();
      }
      
      if (result.message) {
        this.appendMessage(result.message, 'success');
      }
    } else {
      this.appendMessage(result.message, 'error');
    }
  }

  private quit(): void {
    this.isRunning = false;
    term.clear();
    term.moveTo(1, 1);
    term.green('Goodbye!\n');
    
    this.db.close();
    this.wsServer.close();
    term.processExit(0);
  }
}
