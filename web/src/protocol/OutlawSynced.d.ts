import type { OutlawState, OutlawDelta } from "./entities_pb.js";
/** Client-side synced state for a Outlaw entity. */
export declare class SyncedOutlaw {
    readonly entityId: number;
    private _posX;
    private _posY;
    private _revision;
    private _hp;
    private _life;
    constructor(entityId: number);
    get posX(): number;
    get posY(): number;
    get revision(): number;
    get hp(): number;
    get life(): number;
    /** Applies a full state snapshot (used on join / world state). */
    applyState(s: OutlawState): void;
    /** Applies a delta update (only present fields are overwritten). */
    applyDelta(d: OutlawDelta): void;
}
