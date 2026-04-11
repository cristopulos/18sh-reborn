import type { Page } from '@playwright/test';

/**
 * WebSocket Message Interceptor
 * 
 * Captures and provides access to WebSocket messages for testing.
 * Allows verification of message types, payloads, and message flow.
 */

export interface WebSocketMessage {
  type: string;
  payload: unknown;
  direction: 'sent' | 'received';
  timestamp: number;
}

export class WebSocketInterceptor {
  private page: Page;
  private messages: WebSocketMessage[] = [];

  constructor(page: Page) {
    this.page = page;
  }

  /**
   * Initialize interception of WebSocket messages
   */
  async init(): Promise<void> {
    // Enable CDP WebSocket monitoring
    await this.page.evaluateOnNewDocument(() => {
      // Store original WebSocket
      const OriginalWebSocket = window.WebSocket;
      
      // Create interceptor
      window.WebSocket = class InterceptedWebSocket extends OriginalWebSocket {
        constructor(url: string | URL, protocols?: string | string[]) {
          super(url, protocols);
          
          // Capture sent messages
          const originalSend = this.send.bind(this);
          this.send = function(data: string | ArrayBufferLike | Blob | ArrayBufferView) {
            if (typeof data === 'string') {
              try {
                const msg = JSON.parse(data);
                window.__wsMessages.push({
                  type: msg.type,
                  payload: msg.payload,
                  direction: 'sent',
                  timestamp: Date.now()
                });
              } catch (e) {
                // Non-JSON message
              }
            }
            return originalSend(data);
          };
          
          // Capture received messages
          this.addEventListener('message', (event) => {
            if (typeof event.data === 'string') {
              try {
                const msg = JSON.parse(event.data);
                window.__wsMessages.push({
                  type: msg.type,
                  payload: msg.payload,
                  direction: 'received',
                  timestamp: Date.now()
                });
              } catch (e) {
                // Non-JSON message
              }
            }
          });
        }
      };
      
      // Initialize message storage
      (window as any).__wsMessages = [];
    });
  }

  /**
   * Get all captured messages
   */
  async getMessages(): Promise<WebSocketMessage[]> {
    return await this.page.evaluate(() => {
      return (window as any).__wsMessages || [];
    });
  }

  /**
   * Get messages of a specific type
   */
  async getMessagesByType(type: string, direction?: 'sent' | 'received'): Promise<WebSocketMessage[]> {
    const messages = await this.getMessages();
    return messages.filter(msg => {
      if (msg.type !== type) return false;
      if (direction && msg.direction !== direction) return false;
      return true;
    });
  }

  /**
   * Wait for a specific message type
   */
  async waitForMessage(
    type: string, 
    direction: 'sent' | 'received', 
    timeout: number = 5000
  ): Promise<WebSocketMessage | null> {
    const startTime = Date.now();
    
    while (Date.now() - startTime < timeout) {
      const messages = await this.getMessagesByType(type, direction);
      if (messages.length > 0) {
        return messages[messages.length - 1];
      }
      await this.page.waitForTimeout(100);
    }
    
    return null;
  }

  /**
   * Check if a message of specific type was sent/received
   */
  async hasMessage(type: string, direction?: 'sent' | 'received'): Promise<boolean> {
    const messages = await this.getMessagesByType(type, direction);
    return messages.length > 0;
  }

  /**
   * Clear all captured messages
   */
  async clearMessages(): Promise<void> {
    await this.page.evaluate(() => {
      (window as any).__wsMessages = [];
    });
  }

  /**
   * Get the last message of a specific type
   */
  async getLastMessage(type: string, direction?: 'sent' | 'received'): Promise<WebSocketMessage | null> {
    const messages = await this.getMessagesByType(type, direction);
    return messages.length > 0 ? messages[messages.length - 1] : null;
  }
}

/**
 * Helper to setup WebSocket interception on a page
 */
export async function setupWebSocketInterception(page: Page): Promise<WebSocketInterceptor> {
  const interceptor = new WebSocketInterceptor(page);
  await interceptor.init();
  return interceptor;
}
