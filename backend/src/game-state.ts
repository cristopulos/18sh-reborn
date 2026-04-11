// game-state.ts - Game state management with undo history

import {
  GameState,
  Player,
  Company,
  Share,
  RoundType,
  RoundingMethod,
  Currency,
  SerializableGameState,
  serializeGameState,
  CommandResult,
} from './types';

// Deep clone helper
function deepClone<T>(obj: T): T {
  return JSON.parse(JSON.stringify(obj));
}

export class GameStateManager {
  private state: GameState;
  private history: SerializableGameState[] = [];
  private lastCommand: string = '';

  constructor(gameName: string, loadExisting: boolean = false) {
    this.state = {
      gameName,
      players: new Map(),
      companies: new Map(),
      shares: [],
      bankSize: 0,
      currency: '$',
      round: 'SR',
      roundNumber: 1,
      roundingMethod: 'default',
      companyCredits: false,
    };

    if (!loadExisting) {
      this.pushHistory('init');
    }
  }

  // Get current state
  getState(): GameState {
    return this.state;
  }

  getStateCopy(): SerializableGameState {
    return serializeGameState(this.state);
  }

  // Push current state to history before modification
  pushHistory(command: string): void {
    this.history.push(this.getStateCopy());
    this.lastCommand = command;
  }

  // Undo last operation
  undo(): CommandResult {
    if (this.history.length <= 1) {
      return { success: false, message: 'Nothing to undo', stateChanged: false };
    }

    // Remove current state
    this.history.pop();
    
    // Restore previous state
    const previousState = this.history[this.history.length - 1];
    this.state = {
      gameName: previousState.gameName,
      players: new Map(Object.entries(previousState.players)),
      companies: new Map(Object.entries(previousState.companies)),
      shares: previousState.shares,
      bankSize: previousState.bankSize,
      currency: previousState.currency,
      round: previousState.round,
      roundNumber: previousState.roundNumber,
      roundingMethod: previousState.roundingMethod,
      companyCredits: previousState.companyCredits,
    };

    return { 
      success: true, 
      message: `Undid: ${this.lastCommand}`, 
      stateChanged: true 
    };
  }

  // Import state from database
  importState(state: SerializableGameState): void {
    this.state = {
      gameName: state.gameName,
      players: new Map(Object.entries(state.players)),
      companies: new Map(Object.entries(state.companies)),
      shares: state.shares,
      bankSize: state.bankSize,
      currency: state.currency,
      round: state.round,
      roundNumber: state.roundNumber,
      roundingMethod: state.roundingMethod,
      companyCredits: state.companyCredits,
    };
    this.history = [this.getStateCopy()];
  }

  // === Player Operations ===

  addPlayer(name: string, cash: number): CommandResult {
    name = name.toUpperCase();
    if (this.state.players.has(name)) {
      return { success: false, message: `Player ${name} already exists`, stateChanged: false };
    }
    if (this.state.companies.has(name)) {
      return { success: false, message: `Name ${name} is already a company`, stateChanged: false };
    }

    this.pushHistory(`player ${name} ${cash}`);
    this.state.players.set(name, { name, cash, income: 0 });
    return { success: true, message: `Player ${name} created with $${cash}`, stateChanged: true };
  }

  removePlayer(name: string): CommandResult {
    name = name.toUpperCase();
    if (!this.state.players.has(name)) {
      return { success: false, message: `Player ${name} not found`, stateChanged: false };
    }

    this.pushHistory(`remove ${name}`);
    this.state.players.delete(name);
    
    // Remove shares owned by this player
    this.state.shares = this.state.shares.filter(s => s.owner !== name);
    
    return { success: true, message: `Player ${name} removed`, stateChanged: true };
  }

  setPlayerIncome(name: string, amount: number): CommandResult {
    name = name.toUpperCase();
    const player = this.state.players.get(name);
    if (!player) {
      return { success: false, message: `Player ${name} not found`, stateChanged: false };
    }

    this.pushHistory(`${name} income ${amount}`);
    player.income = amount;
    return { success: true, message: `${name} income set to $${amount}`, stateChanged: true };
  }

  // === Company Operations ===

  floatCompany(name: string, cash: number, shareSize: number = 10): CommandResult {
    name = name.toUpperCase();
    if (this.state.companies.has(name)) {
      return { success: false, message: `Company ${name} already exists`, stateChanged: false };
    }
    if (this.state.players.has(name)) {
      return { success: false, message: `Name ${name} is already a player`, stateChanged: false };
    }

    this.pushHistory(`${name} float ${cash} ${shareSize}`);
    this.state.companies.set(name, { name, cash, value: 0, shareSize, income: 0 });
    return { success: true, message: `Company ${name} floated with $${cash} and ${shareSize} shares`, stateChanged: true };
  }

  closeCompany(name: string): CommandResult {
    name = name.toUpperCase();
    if (!this.state.companies.has(name)) {
      return { success: false, message: `Company ${name} not found`, stateChanged: false };
    }

    this.pushHistory(`close ${name}`);
    this.state.companies.delete(name);
    
    // Remove shares of this company
    this.state.shares = this.state.shares.filter(s => s.company !== name);
    
    return { success: true, message: `Company ${name} closed`, stateChanged: true };
  }

  setCompanyValue(name: string, value: number): CommandResult {
    name = name.toUpperCase();
    const company = this.state.companies.get(name);
    if (!company) {
      return { success: false, message: `Company ${name} not found`, stateChanged: false };
    }

    this.pushHistory(`${name} value ${value}`);
    company.value = value;
    return { success: true, message: `${name} value set to $${value}`, stateChanged: true };
  }

  setCompanyIncome(name: string, amount: number): CommandResult {
    name = name.toUpperCase();
    const company = this.state.companies.get(name);
    if (!company) {
      return { success: false, message: `Company ${name} not found`, stateChanged: false };
    }

    this.pushHistory(`${name} income ${amount}`);
    company.income = amount;
    return { success: true, message: `${name} income set to $${amount}`, stateChanged: true };
  }

  setShareSize(name: string, shareSize: number): CommandResult {
    name = name.toUpperCase();
    const company = this.state.companies.get(name);
    if (!company) {
      return { success: false, message: `Company ${name} not found`, stateChanged: false };
    }

    this.pushHistory(`${name} sharesize ${shareSize}`);
    company.shareSize = shareSize;
    return { success: true, message: `${name} share size set to ${shareSize}`, stateChanged: true };
  }

  // === Cash Operations ===

  adjustCash(entity: string, amount: number): CommandResult {
    entity = entity.toUpperCase();
    const player = this.state.players.get(entity);
    const company = this.state.companies.get(entity);

    if (!player && !company) {
      return { success: false, message: `${entity} not found`, stateChanged: false };
    }

    this.pushHistory(`${entity} cash ${amount}`);
    
    if (player) {
      player.cash += amount;
      return { success: true, message: `${entity} cash ${amount >= 0 ? '+' : ''}${amount} → $${player.cash}`, stateChanged: true };
    } else {
      company!.cash += amount;
      return { success: true, message: `${entity} cash ${amount >= 0 ? '+' : ''}${amount} → $${company!.cash}`, stateChanged: true };
    }
  }

  give(from: string, to: string, amount: number): CommandResult {
    from = from.toUpperCase();
    to = to.toUpperCase();

    const fromPlayer = this.state.players.get(from);
    const fromCompany = this.state.companies.get(from);
    const toPlayer = this.state.players.get(to);
    const toCompany = this.state.companies.get(to);

    if (!fromPlayer && !fromCompany) {
      return { success: false, message: `Sender ${from} not found`, stateChanged: false };
    }
    if (!toPlayer && !toCompany) {
      return { success: false, message: `Recipient ${to} not found`, stateChanged: false };
    }

    this.pushHistory(`${from} give ${amount} to ${to}`);

    const fromEntity = fromPlayer || fromCompany!;
    const toEntity = toPlayer || toCompany!;

    fromEntity.cash -= amount;
    toEntity.cash += amount;

    return { success: true, message: `${from} gives $${amount} to ${to}`, stateChanged: true };
  }

  payIncome(): CommandResult {
    this.pushHistory('pay income');
    
    let messages: string[] = [];
    
    // Pay player income
    for (const [name, player] of this.state.players) {
      if (player.income > 0) {
        player.cash += player.income;
        messages.push(`${name}: +$${player.income}`);
      }
    }

    // Pay company income
    for (const [name, company] of this.state.companies) {
      if (company.income > 0) {
        company.cash += company.income;
        messages.push(`${name}: +$${company.income}`);
      }
    }

    return { 
      success: true, 
      message: messages.length > 0 ? messages.join(', ') : 'No income to pay', 
      stateChanged: true 
    };
  }

  // === Share Operations ===

  buyShares(buyer: string, count: number, company: string, price?: number, source?: string): CommandResult {
    buyer = buyer.toUpperCase();
    company = company.toUpperCase();
    source = source?.toUpperCase();

    const buyerPlayer = this.state.players.get(buyer);
    const buyerCompany = this.state.companies.get(buyer);
    const targetCompany = this.state.companies.get(company);

    if (!buyerPlayer && !buyerCompany) {
      return { success: false, message: `Buyer ${buyer} not found`, stateChanged: false };
    }
    if (!targetCompany) {
      return { success: false, message: `Company ${company} not found`, stateChanged: false };
    }

    const totalCost = price ? price * count : 0;
    const buyerEntity = buyerPlayer || buyerCompany!;

    if (totalCost > 0 && buyerEntity.cash < totalCost) {
      return { success: false, message: `${buyer} doesn't have enough cash`, stateChanged: false };
    }

    // Check share limit (except for pool which is unlimited)
    if (source !== 'POOL' && source !== undefined) {
      const sourceShares = this.getSharesHeld(source, company);
      if (sourceShares < count) {
        return { success: false, message: `${source} doesn't have enough ${company} shares`, stateChanged: false };
      }
    }

    this.pushHistory(`${buyer} buys ${count} ${company}${price ? ` @${price}` : ''}${source ? ` from ${source}` : ''}`);

    // Deduct cost from buyer
    if (totalCost > 0) {
      buyerEntity.cash -= totalCost;
    }

    // Pay seller if specified
    if (source && source !== 'POOL' && price) {
      const sourcePlayer = this.state.players.get(source);
      const sourceCompany = this.state.companies.get(source);
      if (sourcePlayer) sourcePlayer.cash += totalCost;
      if (sourceCompany) sourceCompany.cash += totalCost;
      
      // Remove shares from source
      this.removeShares(source, company, count);
    }

    // Add shares to buyer
    this.addShares(buyer, company, count);

    return { 
      success: true, 
      message: `${buyer} buys ${count} ${company}${price ? ` @${price}` : ''}`, 
      stateChanged: true 
    };
  }

  sellShares(seller: string, count: number, company: string, price?: number): CommandResult {
    seller = seller.toUpperCase();
    company = company.toUpperCase();

    const sellerPlayer = this.state.players.get(seller);
    const sellerCompany = this.state.companies.get(seller);
    const targetCompany = this.state.companies.get(company);

    if (!sellerPlayer && !sellerCompany) {
      return { success: false, message: `Seller ${seller} not found`, stateChanged: false };
    }
    if (!targetCompany) {
      return { success: false, message: `Company ${company} not found`, stateChanged: false };
    }

    const ownedShares = this.getSharesHeld(seller, company);
    if (ownedShares < count) {
      return { success: false, message: `${seller} only has ${ownedShares} ${company} shares`, stateChanged: false };
    }

    this.pushHistory(`${seller} sells ${count} ${company}${price ? ` @${price}` : ''}`);

    const sellerEntity = sellerPlayer || sellerCompany!;
    const totalRevenue = price ? price * count : 0;

    // Add money to seller
    if (totalRevenue > 0) {
      sellerEntity.cash += totalRevenue;
    }

    // Remove shares from seller
    this.removeShares(seller, company, count);

    return { 
      success: true, 
      message: `${seller} sells ${count} ${company}${price ? ` @${price}` : ''}`, 
      stateChanged: true 
    };
  }

  shortShares(player: string, count: number, company: string, price?: number): CommandResult {
    player = player.toUpperCase();
    company = company.toUpperCase();

    const targetPlayer = this.state.players.get(player);
    const targetCompany = this.state.companies.get(company);

    if (!targetPlayer) {
      return { success: false, message: `Player ${player} not found`, stateChanged: false };
    }
    if (!targetCompany) {
      return { success: false, message: `Company ${company} not found`, stateChanged: false };
    }

    // Can't short if already own shares
    const ownedShares = this.getSharesHeld(player, company);
    if (ownedShares > 0) {
      return { success: false, message: `${player} owns ${ownedShares} ${company} shares - cannot short`, stateChanged: false };
    }

    this.pushHistory(`${player} short ${count} ${company}${price ? ` @${price}` : ''}`);

    const totalRevenue = price ? price * count : 0;
    if (totalRevenue > 0) {
      targetPlayer.cash += totalRevenue;
    }

    // Add negative shares
    this.addShares(player, company, -count);

    return { 
      success: true, 
      message: `${player} shorts ${count} ${company}${price ? ` @${price}` : ''}`, 
      stateChanged: true 
    };
  }

  // === Dividends ===

  payDividends(company: string, totalAmount: number, isHalf: boolean = false): CommandResult {
    company = company.toUpperCase();
    const targetCompany = this.state.companies.get(company);

    if (!targetCompany) {
      return { success: false, message: `Company ${company} not found`, stateChanged: false };
    }

    const shareSize = targetCompany.shareSize;
    let messages: string[] = [];

    this.pushHistory(`${company} ${isHalf ? 'half' : ''}dividends ${totalAmount}`);

    if (isHalf) {
      // Half dividend logic
      let companyShare: number;
      let sharePayment: number;

      switch (this.state.roundingMethod) {
        case 'up':
          companyShare = Math.ceil(totalAmount / 2);
          sharePayment = Math.floor(totalAmount / 2);
          break;
        case '1837':
          const exactPerShare = (totalAmount / 2) / shareSize;
          sharePayment = Math.floor(exactPerShare);
          const totalToShareholders = sharePayment * shareSize;
          companyShare = totalAmount - totalToShareholders;
          break;
        default: // 'default' - round down for company
          companyShare = Math.floor(totalAmount / 2);
          sharePayment = Math.ceil(totalAmount / 2);
          break;
      }

      targetCompany.cash += companyShare;
      messages.push(`${company} retains $${companyShare}`);

      // Distribute share payments
      const shares = this.state.shares.filter(s => s.company === company);
      for (const share of shares) {
        const ownerPlayer = this.state.players.get(share.owner);
        const ownerCompany = this.state.companies.get(share.owner);
        const owner = ownerPlayer || ownerCompany;
        
        if (owner) {
          const payment = sharePayment * Math.abs(share.count);
          if (share.count < 0) {
            // Short position - must pay
            owner.cash -= payment;
          } else {
            // Long position - receive payment
            owner.cash += payment;
          }
          messages.push(`${share.owner}: ${share.count < 0 ? '-' : '+'}$${payment}`);
        }
      }
    } else {
      // Full dividend
      const perShare = Math.floor(totalAmount / shareSize);

      const shares = this.state.shares.filter(s => s.company === company);
      for (const share of shares) {
        const ownerPlayer = this.state.players.get(share.owner);
        const ownerCompany = this.state.companies.get(share.owner);
        const owner = ownerPlayer || ownerCompany;
        
        if (owner) {
          const payment = perShare * Math.abs(share.count);
          if (share.count < 0) {
            // Short position - must pay
            owner.cash -= payment;
          } else {
            // Long position - receive payment
            owner.cash += payment;
          }
          messages.push(`${share.owner}: ${share.count < 0 ? '-' : '+'}$${payment}`);
        }
      }
    }

    return { 
      success: true, 
      message: messages.join(', '), 
      stateChanged: true 
    };
  }

  // === Game Settings ===

  setBankSize(size: number, currency: Currency = '$'): CommandResult {
    this.pushHistory(`banksize ${currency}${size}`);
    this.state.bankSize = size;
    this.state.currency = currency;
    return { success: true, message: `Bank size set to ${currency}${size}`, stateChanged: true };
  }

  setRounding(method: RoundingMethod): CommandResult {
    this.pushHistory(`rounding ${method}`);
    this.state.roundingMethod = method;
    return { success: true, message: `Rounding method set to ${method}`, stateChanged: true };
  }

  toggleCompanyCredits(): CommandResult {
    this.pushHistory('companycredits');
    this.state.companyCredits = !this.state.companyCredits;
    return { success: true, message: `Company credits ${this.state.companyCredits ? 'enabled' : 'disabled'}`, stateChanged: true };
  }

  nextRound(type: RoundType): CommandResult {
    this.pushHistory(`next ${type}`);
    
    if (type === 'OR' && this.state.round === 'OR') {
      this.state.roundNumber++;
      // Pay income at start of each OR
      return this.payIncome();
    }
    
    this.state.round = type;
    if (type === 'SR') {
      this.state.roundNumber++;
    } else {
      // Pay income at start of OR
      return this.payIncome();
    }

    return { success: true, message: `Next ${type} ${this.state.roundNumber}`, stateChanged: true };
  }

  // === Utility Methods ===

  private getSharesHeld(owner: string, company: string): number {
    const share = this.state.shares.find(s => s.owner === owner && s.company === company);
    return share?.count ?? 0;
  }

  private addShares(owner: string, company: string, count: number): void {
    const existing = this.state.shares.find(s => s.owner === owner && s.company === company);
    if (existing) {
      existing.count += count;
      // Remove if zero
      if (existing.count === 0) {
        this.state.shares = this.state.shares.filter(s => !(s.owner === owner && s.company === company));
      }
    } else {
      this.state.shares.push({ owner, company, count });
    }
  }

  private removeShares(owner: string, company: string, count: number): void {
    const existing = this.state.shares.find(s => s.owner === owner && s.company === company);
    if (existing) {
      existing.count -= count;
      if (existing.count === 0) {
        this.state.shares = this.state.shares.filter(s => !(s.owner === owner && s.company === company));
      }
    }
  }

  // Get remaining bank
  getBankRemaining(): number {
    if (this.state.bankSize === 0) return 0;
    
    let playerCash = 0;
    for (const player of this.state.players.values()) {
      playerCash += player.cash;
    }

    if (!this.state.companyCredits) {
      for (const company of this.state.companies.values()) {
        playerCash += company.cash;
      }
    }

    return this.state.bankSize - playerCash;
  }

  // Calculate player values
  getPlayerValues(): { name: string; cash: number; shares: number; total: number }[] {
    const values: { name: string; cash: number; shares: number; total: number }[] = [];

    for (const [name, player] of this.state.players) {
      let shareValue = 0;
      
      for (const share of this.state.shares) {
        if (share.owner === name) {
          const company = this.state.companies.get(share.company);
          if (company) {
            shareValue += company.value * share.count;
          }
        }
      }

      values.push({
        name,
        cash: player.cash,
        shares: shareValue,
        total: player.cash + shareValue,
      });
    }

    return values.sort((a, b) => b.total - a.total);
  }
}
