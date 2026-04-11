// commands.ts - Command parser and executor

import { GameStateManager } from './game-state';
import { CommandResult, Currency, RoundingMethod, RoundType, SerializableGameState } from './types';

export class CommandParser {
  constructor(private gameState: GameStateManager) {}

  parse(input: string): CommandResult {
    const trimmed = input.trim();
    if (!trimmed) {
      return { success: true, message: '', stateChanged: false };
    }

    // Remove comments
    const command = trimmed.split('#')[0].trim();
    if (!command) {
      return { success: true, message: '', stateChanged: false };
    }

    const tokens = command.split(/\s+/);
    const cmd = tokens[0].toLowerCase();

    switch (cmd) {
      // Player commands
      case 'player':
      case 'p':
        return this.parsePlayerCommand(tokens);

      case 'remove':
      case 'rem':
        return this.parseRemoveCommand(tokens);

      // Company commands
      case 'float':
      case 'f':
        return this.parseFloatCommand(tokens);

      case 'close':
      case 'cl':
        return this.parseCloseCommand(tokens);

      case 'value':
      case 'val':
      case 'v':
        return this.parseValueCommand(tokens);

      case 'sharesize':
      case 'size':
        return this.parseShareSizeCommand(tokens);

      case 'income':
      case 'inc':
        return this.parseIncomeCommand(tokens);

      // Cash commands
      case 'cash':
      case 'c':
        return this.parseCashCommand(tokens);

      case 'give':
      case 'g':
        return this.parseGiveCommand(tokens);

      // Share commands
      case 'buy':
      case 'b':
        return this.parseBuyCommand(tokens);

      case 'sell':
      case 's':
        return this.parseSellCommand(tokens);

      case 'short':
        return this.parseShortCommand(tokens);

      // Dividend commands
      case 'dividends':
      case 'dividend':
      case 'div':
      case 'd':
      case 'pays':
      case 'pay':
      case 'pa':
        return this.parseDividendsCommand(tokens, false);

      case 'halfdividends':
      case 'halfdividend':
      case 'half':
      case 'h':
        return this.parseDividendsCommand(tokens, true);

      // Game settings
      case 'banksize':
      case 'bank':
        return this.parseBankSizeCommand(tokens);

      case 'rounding':
      case 'round':
        return this.parseRoundingCommand(tokens);

      case 'companycredits':
      case 'cc':
        return this.gameState.toggleCompanyCredits();

      case 'next':
      case 'n':
        return this.parseNextCommand(tokens);

      case 'undo':
      case 'u':
        return this.gameState.undo();

      // Info commands (read-only)
      case 'holdings':
      case 'hld':
        return this.showHoldings();

      case 'values':
      case 'valuations':
        return this.showValues();

      case 'companies':
      case 'co':
        return this.showCompanies();

      case 'help':
      case '?':
        return this.showHelp();

      case 'quit':
      case 'exit':
      case 'q':
        return { success: true, message: 'QUIT', stateChanged: false };

      // Check for "entity action" pattern
      default:
        return this.parseEntityCommand(tokens);
    }
  }

  private parsePlayerCommand(tokens: string[]): CommandResult {
    // player <name> <cash>  or  <name> player <cash>
    if (tokens.length < 3) {
      return { success: false, message: 'Usage: player <name> <cash>', stateChanged: false };
    }

    let name: string;
    let cashStr: string;

    if (tokens[0].toLowerCase() === 'player' || tokens[0].toLowerCase() === 'p') {
      name = tokens[1];
      cashStr = tokens[2];
    } else {
      name = tokens[0];
      cashStr = tokens[2];
    }

    const cash = parseInt(cashStr, 10);
    if (isNaN(cash)) {
      return { success: false, message: `Invalid cash amount: ${cashStr}`, stateChanged: false };
    }

    return this.gameState.addPlayer(name, cash);
  }

  private parseRemoveCommand(tokens: string[]): CommandResult {
    if (tokens.length < 2) {
      return { success: false, message: 'Usage: remove <player>', stateChanged: false };
    }
    return this.gameState.removePlayer(tokens[1]);
  }

  private parseFloatCommand(tokens: string[]): CommandResult {
    // <company> float <cash> [<sharesize>]  or  float <company> <cash> [<sharesize>]
    if (tokens.length < 3) {
      return { success: false, message: 'Usage: <company> float <cash> [sharesize]', stateChanged: false };
    }

    let company: string;
    let cashStr: string;
    let shareSize = 10;

    if (tokens[0].toLowerCase() === 'float' || tokens[0].toLowerCase() === 'f') {
      company = tokens[1];
      cashStr = tokens[2];
      if (tokens[3]) shareSize = parseInt(tokens[3], 10);
    } else {
      company = tokens[0];
      cashStr = tokens[2];
      if (tokens[3]) shareSize = parseInt(tokens[3], 10);
    }

    const cash = parseInt(cashStr, 10);
    if (isNaN(cash)) {
      return { success: false, message: `Invalid cash amount: ${cashStr}`, stateChanged: false };
    }
    if (isNaN(shareSize)) {
      return { success: false, message: `Invalid share size`, stateChanged: false };
    }

    return this.gameState.floatCompany(company, cash, shareSize);
  }

  private parseCloseCommand(tokens: string[]): CommandResult {
    if (tokens.length < 2) {
      return { success: false, message: 'Usage: close <company>', stateChanged: false };
    }
    return this.gameState.closeCompany(tokens[1]);
  }

  private parseValueCommand(tokens: string[]): CommandResult {
    // <company> value <amount>
    if (tokens.length < 3) {
      return { success: false, message: 'Usage: <company> value <amount>', stateChanged: false };
    }

    const company = tokens[0];
    const value = parseInt(tokens[2], 10);
    if (isNaN(value)) {
      return { success: false, message: `Invalid value: ${tokens[2]}`, stateChanged: false };
    }

    return this.gameState.setCompanyValue(company, value);
  }

  private parseShareSizeCommand(tokens: string[]): CommandResult {
    // <company> sharesize <size>
    if (tokens.length < 3) {
      return { success: false, message: 'Usage: <company> sharesize <size>', stateChanged: false };
    }

    const company = tokens[0];
    const size = parseInt(tokens[2], 10);
    if (isNaN(size)) {
      return { success: false, message: `Invalid share size: ${tokens[2]}`, stateChanged: false };
    }

    return this.gameState.setShareSize(company, size);
  }

  private parseIncomeCommand(tokens: string[]): CommandResult {
    // <entity> income <amount>
    if (tokens.length < 3) {
      return { success: false, message: 'Usage: <player|company> income <amount>', stateChanged: false };
    }

    const entity = tokens[0];
    const amount = parseInt(tokens[2], 10);
    if (isNaN(amount)) {
      return { success: false, message: `Invalid income: ${tokens[2]}`, stateChanged: false };
    }

    // Try player first, then company
    const playerResult = this.gameState.setPlayerIncome(entity, amount);
    if (playerResult.success) return playerResult;

    return this.gameState.setCompanyIncome(entity, amount);
  }

  private parseCashCommand(tokens: string[]): CommandResult {
    // <entity> cash <amount>
    if (tokens.length < 3) {
      return { success: false, message: 'Usage: <player|company> cash <amount>', stateChanged: false };
    }

    const entity = tokens[0];
    const amount = parseInt(tokens[2], 10);
    if (isNaN(amount)) {
      return { success: false, message: `Invalid amount: ${tokens[2]}`, stateChanged: false };
    }

    return this.gameState.adjustCash(entity, amount);
  }

  private parseGiveCommand(tokens: string[]): CommandResult {
    // <from> give <amount> to <to>
    if (tokens.length < 5) {
      return { success: false, message: 'Usage: <from> give <amount> to <to>', stateChanged: false };
    }

    const from = tokens[0];
    const amount = parseInt(tokens[2], 10);
    const to = tokens[4];

    if (isNaN(amount)) {
      return { success: false, message: `Invalid amount: ${tokens[2]}`, stateChanged: false };
    }

    return this.gameState.give(from, to, amount);
  }

  private parseBuyCommand(tokens: string[]): CommandResult {
    // <buyer> buys [<count>] <company> [@<price>] [from <source>]
    // or: buy <buyer> <count> <company> <price> <source>
    if (tokens.length < 3) {
      return { success: false, message: 'Usage: <buyer> buys [count] <company> [@price] [from source]', stateChanged: false };
    }

    const buyer = tokens[0];
    let count = 1;
    let company: string;
    let price: number | undefined;
    let source: string | undefined;

    // Find where the company is and count
    let companyIdx = 2;
    const countMaybe = parseInt(tokens[2], 10);
    if (!isNaN(countMaybe)) {
      count = countMaybe;
      companyIdx = 3;
    }

    if (tokens.length <= companyIdx) {
      return { success: false, message: 'Missing company name', stateChanged: false };
    }

    company = tokens[companyIdx];

    // Look for @price and from source
    for (let i = companyIdx + 1; i < tokens.length; i++) {
      const token = tokens[i];
      if (token.startsWith('@')) {
        price = parseInt(token.slice(1), 10);
        if (isNaN(price)) {
          return { success: false, message: `Invalid price: ${token}`, stateChanged: false };
        }
      } else if (token.toLowerCase() === 'from' && i + 1 < tokens.length) {
        source = tokens[i + 1];
      }
    }

    return this.gameState.buyShares(buyer, count, company, price, source);
  }

  private parseSellCommand(tokens: string[]): CommandResult {
    // <seller> sells [<count>] <company> [@<price>]
    if (tokens.length < 3) {
      return { success: false, message: 'Usage: <seller> sells [count] <company> [@price]', stateChanged: false };
    }

    const seller = tokens[0];
    let count = 1;
    let company: string;
    let price: number | undefined;

    // Find where the company is and count
    let companyIdx = 2;
    const countMaybe = parseInt(tokens[2], 10);
    if (!isNaN(countMaybe)) {
      count = countMaybe;
      companyIdx = 3;
    }

    if (tokens.length <= companyIdx) {
      return { success: false, message: 'Missing company name', stateChanged: false };
    }

    company = tokens[companyIdx];

    // Look for @price
    for (const token of tokens) {
      if (token.startsWith('@')) {
        price = parseInt(token.slice(1), 10);
        if (isNaN(price)) {
          return { success: false, message: `Invalid price: ${token}`, stateChanged: false };
        }
      }
    }

    return this.gameState.sellShares(seller, count, company, price);
  }

  private parseShortCommand(tokens: string[]): CommandResult {
    // <player> short <count> <company> [@<price>]
    if (tokens.length < 4) {
      return { success: false, message: 'Usage: <player> short <count> <company> [@price]', stateChanged: false };
    }

    const player = tokens[0];
    const count = parseInt(tokens[2], 10);
    const company = tokens[3];
    let price: number | undefined;

    if (isNaN(count)) {
      return { success: false, message: `Invalid count: ${tokens[2]}`, stateChanged: false };
    }

    // Look for @price
    for (const token of tokens) {
      if (token.startsWith('@')) {
        price = parseInt(token.slice(1), 10);
        if (isNaN(price)) {
          return { success: false, message: `Invalid price: ${token}`, stateChanged: false };
        }
      }
    }

    return this.gameState.shortShares(player, count, company, price);
  }

  private parseDividendsCommand(tokens: string[], isHalf: boolean): CommandResult {
    // <company> [half]dividends <amount>
    if (tokens.length < 3) {
      return { success: false, message: `Usage: <company> ${isHalf ? 'half' : ''}dividends <amount>`, stateChanged: false };
    }

    const company = tokens[0];
    const amount = parseInt(tokens[2], 10);

    if (isNaN(amount)) {
      return { success: false, message: `Invalid amount: ${tokens[2]}`, stateChanged: false };
    }

    return this.gameState.payDividends(company, amount, isHalf);
  }

  private parseBankSizeCommand(tokens: string[]): CommandResult {
    // banksize [<currency>]<size>
    if (tokens.length < 2) {
      return { success: false, message: 'Usage: banksize [<currency>]<size>', stateChanged: false };
    }

    let sizeStr = tokens[1];
    let currency: Currency = '$';

    // Check for currency prefix
    const currencyMap: Record<string, Currency> = {
      '£': '£', 'P': '£', 'GBP': '£', 'POUND': '£',
      '€': '€', 'E': '€', 'EUR': '€', 'EURO': '€',
      '$': '$', 'S': '$', 'DLR': '$', 'DOLLAR': '$',
      '¥': '¥', 'Y': '¥', 'YEN': '¥',
    };

    for (const [prefix, curr] of Object.entries(currencyMap)) {
      if (sizeStr.toUpperCase().startsWith(prefix)) {
        currency = curr;
        sizeStr = sizeStr.slice(prefix.length);
        break;
      }
    }

    const size = parseInt(sizeStr, 10);
    if (isNaN(size)) {
      return { success: false, message: `Invalid bank size: ${tokens[1]}`, stateChanged: false };
    }

    return this.gameState.setBankSize(size, currency);
  }

  private parseRoundingCommand(tokens: string[]): CommandResult {
    // rounding <method>
    if (tokens.length < 2) {
      return { success: false, message: 'Usage: rounding <default|up|1837>', stateChanged: false };
    }

    const method = tokens[1].toLowerCase() as RoundingMethod;
    if (!['default', 'up', '1837'].includes(method)) {
      return { success: false, message: `Invalid rounding method: ${tokens[1]}`, stateChanged: false };
    }

    return this.gameState.setRounding(method);
  }

  private parseNextCommand(tokens: string[]): CommandResult {
    // next <SR|OR>
    if (tokens.length < 2) {
      return { success: false, message: 'Usage: next <SR|OR>', stateChanged: false };
    }

    const type = tokens[1].toUpperCase() as RoundType;
    if (type !== 'SR' && type !== 'OR') {
      return { success: false, message: `Invalid round type: ${tokens[1]}`, stateChanged: false };
    }

    return this.gameState.nextRound(type);
  }

  private parseEntityCommand(tokens: string[]): CommandResult {
    // Handle patterns like: <entity> <action> <args>
    // Try to detect: <name> player <cash>, <name> float <cash>, <name> buys ..., etc.
    
    if (tokens.length < 2) {
      return { success: false, message: `Unknown command: ${tokens[0]}`, stateChanged: false };
    }

    const action = tokens[1].toLowerCase();

    switch (action) {
      case 'player':
      case 'p':
        return this.parsePlayerCommand(tokens);
      case 'float':
      case 'f':
        return this.parseFloatCommand(tokens);
      case 'buys':
      case 'buy':
      case 'b':
        return this.parseBuyCommand(tokens);
      case 'sells':
      case 'sell':
      case 's':
        return this.parseSellCommand(tokens);
      case 'short':
        return this.parseShortCommand(tokens);
      case 'cash':
      case 'c':
        return this.parseCashCommand(tokens);
      case 'income':
      case 'inc':
        return this.parseIncomeCommand(tokens);
      case 'value':
      case 'val':
      case 'v':
        return this.parseValueCommand(tokens);
      case 'sharesize':
      case 'size':
        return this.parseShareSizeCommand(tokens);
      case 'dividends':
      case 'dividend':
      case 'div':
      case 'd':
      case 'pays':
      case 'pay':
      case 'pa':
        return this.parseDividendsCommand(tokens, false);
      case 'halfdividends':
      case 'halfdividend':
      case 'half':
      case 'h':
        return this.parseDividendsCommand(tokens, true);
      case 'give':
      case 'g':
        return this.parseGiveCommand(tokens);
      default:
        return { success: false, message: `Unknown command: ${tokens.join(' ')}`, stateChanged: false };
    }
  }

  // Info commands (read-only)
  private showHoldings(): CommandResult {
    const state = this.gameState.getState();
    let output = '\n=== HOLDINGS ===\n';

    // Show players
    for (const [name, player] of state.players) {
      output += `\n${name}: $${player.cash}`;
      if (player.income > 0) output += ` (income: $${player.income})`;
      
      const shares = state.shares.filter(s => s.owner === name);
      if (shares.length > 0) {
        output += '\n  Shares: ' + shares.map(s => `${s.count} ${s.company}`).join(', ');
      }
    }

    // Show companies
    for (const [name, company] of state.companies) {
      output += `\n\n${name}: $${company.cash}`;
      if (company.income > 0) output += ` (income: $${company.income})`;
      output += ` | Value: $${company.value} | ${company.shareSize}-share`;
      
      const shares = state.shares.filter(s => s.company === name && s.count > 0);
      const totalInPlay = shares.reduce((sum, s) => sum + s.count, 0);
      output += ` | ${totalInPlay}/${company.shareSize} in play`;
    }

    const bank = this.gameState.getBankRemaining();
    if (bank > 0) {
      output += `\n\nBank remaining: $${bank}`;
    }

    return { success: true, message: output, stateChanged: false };
  }

  private showValues(): CommandResult {
    const values = this.gameState.getPlayerValues();
    let output = '\n=== PLAYER VALUES ===\n';
    
    for (const v of values) {
      output += `\n${v.name}: $${v.total} (cash: $${v.cash}, shares: $${v.shares})`;
    }

    return { success: true, message: output, stateChanged: false };
  }

  private showCompanies(): CommandResult {
    const state = this.gameState.getState();
    let output = '\n=== COMPANIES ===\n';

    for (const [name, company] of state.companies) {
      output += `\n${name}: $${company.value} | ${company.shareSize}-share`;
      
      // Show ownership
      const ownership: string[] = [];
      const shares = state.shares.filter(s => s.company === name);
      for (const share of shares) {
        const pct = (Math.abs(share.count) / company.shareSize * 100).toFixed(0);
        ownership.push(`${share.owner} ${share.count} (${pct}%)`);
      }
      
      if (ownership.length > 0) {
        output += '\n  ' + ownership.join(', ');
      }
    }

    return { success: true, message: output, stateChanged: false };
  }

  private showHelp(): CommandResult {
    const help = `
=== 18SH COMMANDS ===

PLAYERS:
  <name> player <cash>    Create player with starting cash
  remove <player>         Remove player

COMPANIES:
  <company> float <cash> [size]  Float company
  close <company>         Close company
  <company> value <n>     Set share price
  <company> sharesize <n> Set share size

CASH:
  <entity> cash <n>       Adjust cash (+/-)
  <from> give <n> to <to> Transfer cash

SHARES:
  <buyer> buys [n] <co> [@price] [from <src>]  Buy shares
  <seller> sells [n] <co> [@price]             Sell shares
  <player> short <n> <co> [@price]             Short shares

DIVIDENDS:
  <company> dividends <total>       Pay dividends
  <company> halfdividends <total>   Pay half dividends

OTHER:
  <entity> income <n>     Set income (paid each OR)
  next <SR|OR>            Advance round
  undo                    Undo last command
  banksize [<curr>]<n>    Set bank size
  rounding <method>       Set half-dividend rounding
  companycredits          Toggle company credits mode

INFO:
  holdings                Show all holdings
  values                  Show player net worth
  companies               Show companies
  help                    Show this help
  quit                    Exit
`;
    return { success: true, message: help, stateChanged: false };
  }
}
