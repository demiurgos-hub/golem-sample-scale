import type { ProjectileState, ProjectileDelta } from "./entities_pb.js";
/** Client-side synced state for a Projectile entity. */
export declare class SyncedProjectile {
    readonly entityId: number;
    private _posX;
    private _posY;
    private _revision;
    private _source;
    private _vx;
    private _vy;
    constructor(entityId: number);
    get posX(): number;
    get posY(): number;
    get revision(): number;
    get source(): number;
    get vx(): number;
    get vy(): number;
    /** Applies a full state snapshot (used on join / world state). */
    applyState(s: ProjectileState): void;
    /** Applies a delta update (only present fields are overwritten). */
    applyDelta(d: ProjectileDelta): void;
}
