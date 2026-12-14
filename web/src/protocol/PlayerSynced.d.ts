import type { PlayerState, PlayerDelta } from "./entities_pb.js";
/** Client-side synced state for a Player entity. */
export declare class SyncedPlayer {
    readonly entityId: number;
    private _posX;
    private _posY;
    private _revision;
    private _hp;
    private _self;
    private _life;
    constructor(entityId: number);
    get posX(): number;
    get posY(): number;
    get revision(): number;
    get hp(): number;
    get self(): boolean;
    get life(): number;
    /** Applies a full state snapshot (used on join / world state). */
    applyState(s: PlayerState): void;
    /** Applies a delta update (only present fields are overwritten). */
    applyDelta(d: PlayerDelta): void;
}
