// main.ts - Entry point for 18SH backend

import { TUI } from './tui';
import { GameDatabase } from './database';

function generateGameName(): string {
  const now = new Date();
  const date = now.toISOString().split('T')[0];
  const time = now.toTimeString().split(' ')[0].replace(/:/g, '-');
  return `${date}_${time}`;
}

async function main(): Promise<void> {
  // Parse arguments
  const args = process.argv.slice(2);
  let gameName: string | undefined;
  let port = 8080;
  let listGames = false;

  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    
    if (arg === '--help' || arg === '-h') {
      console.log(`
18SH - 18xx Shell Backend

Usage: node main.js [options] [game-name]

Options:
  -h, --help          Show this help message
  -p, --port <port>   WebSocket server port (default: 8080)
  -l, --list          List saved games

Examples:
  node main.js                    Start new game with auto-generated name
  node main.js mygame             Open or create game 'mygame'
  node main.js -p 9000 mygame     Use port 9000
  node main.js -l                 List all saved games
`);
      process.exit(0);
    } else if (arg === '--port' || arg === '-p') {
      port = parseInt(args[++i], 10);
      if (isNaN(port)) {
        console.error('Invalid port number');
        process.exit(1);
      }
    } else if (arg === '--list' || arg === '-l') {
      listGames = true;
    } else if (!gameName && !arg.startsWith('-')) {
      gameName = arg;
    }
  }

  if (listGames) {
    const games = GameDatabase.listGames();
    if (games.length === 0) {
      console.log('No saved games found.');
    } else {
      console.log('Saved games:');
      games.forEach(g => console.log(`  - ${g}`));
    }
    process.exit(0);
  }

  if (!gameName) {
    gameName = generateGameName();
    console.log(`Starting new game: ${gameName}`);
  } else {
    const games = GameDatabase.listGames();
    if (games.includes(gameName)) {
      console.log(`Loading game: ${gameName}`);
    } else {
      console.log(`Creating new game: ${gameName}`);
    }
  }

  const tui = new TUI(gameName, port);
  await tui.start();
}

main().catch(err => {
  console.error('Error:', err);
  process.exit(1);
});
