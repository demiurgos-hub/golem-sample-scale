import type { SyncedEntity } from "./EntityManager.js";
import type { EntityManagerLike, Unsubscribe } from "golem-engine";
import type { ImpactEvent, NoticeEvent, ShotLaunchedEvent, ShotStoppedEvent } from "./events_pb.js";
import { ServerEvent } from "./events_pb.js";
/** Manages server-to-client events and dispatches incoming ServerEvent messages. */
export declare class EventManager {
    private _entities;
    private _onImpact;
    private _onNotice;
    private _onShotLaunched;
    private _onShotStopped;
    constructor(entities: EntityManagerLike);
    /** Register a handler for the session Impact event. Returns an unsubscribe function. */
    onImpact(fn: (e: ImpactEvent) => void): () => void;
    /** Register a handler for the session Notice event. Returns an unsubscribe function. */
    onNotice(fn: (e: NoticeEvent) => void): () => void;
    /** Register a handler for the session ShotLaunched event. Returns an unsubscribe function. */
    onShotLaunched(fn: (e: ShotLaunchedEvent) => void): () => void;
    /** Register a handler for the session ShotStopped event. Returns an unsubscribe function. */
    onShotStopped(fn: (e: ShotStoppedEvent) => void): () => void;
    /** Subscribe to every entity-targeted event in schema order. */
    subscribeEntityEvents(dispatch: (entity: SyncedEntity, eventName: string, event: unknown) => void): Unsubscribe;
    /** Process a decoded ServerEvent from the server. */
    applyUpdate(update: ServerEvent): void;
    /** @internal — decode and dispatch a raw ServerEvent frame. */
    applyRaw(bytes: Uint8Array): void;
}
