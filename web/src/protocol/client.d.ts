import { GameClient } from "golem-engine";
export type { EntityLifecycle } from "golem-engine";
import { EntityManager } from "./EntityManager.js";
import { EventManager } from "./EventManager.js";
export { buildInputCommand } from "./EntityManager.js";
export { EventManager } from "./EventManager.js";
/** GameClient with the generated managers exposed as concrete types. */
export type Client = GameClient & {
    readonly entities: EntityManager;
    readonly events: EventManager;
};
/** Build and send a Input command using the default reliable delivery mode. */
export declare function sendInput(client: GameClient, entityId: number, action: number, dx: number, dy: number, life: number, seq: number): void;
/** Build and send a Input command using reliable ordered delivery. */
export declare function sendInputOrdered(client: GameClient, entityId: number, action: number, dx: number, dy: number, life: number, seq: number): void;
/** Create a Client wired to the generated EntityManager and protobuf codec. */
export declare function createClient(): Client;
