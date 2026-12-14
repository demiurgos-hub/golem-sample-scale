import type { DeputyState, DeputyDelta } from "./entities_pb.js";
/** Client-side synced state for a Deputy entity. */
export declare class SyncedDeputy {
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
    applyState(s: DeputyState): void;
    /** Applies a delta update (only present fields are overwritten). */
    applyDelta(d: DeputyDelta): void;
}
