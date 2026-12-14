import type { CharacterState, CharacterDelta } from "./entities_pb.js";
/** Client-side synced state for a Character entity. */
export declare class SyncedCharacter {
    readonly entityId: number;
    private _posX;
    private _posY;
    private _revision;
    private _kind;
    private _hp;
    private _self;
    private _life;
    constructor(entityId: number);
    get posX(): number;
    get posY(): number;
    get revision(): number;
    get kind(): number;
    get hp(): number;
    get self(): boolean;
    get life(): number;
    /** Applies a full state snapshot (used on join / world state). */
    applyState(s: CharacterState): void;
    /** Applies a delta update (only present fields are overwritten). */
    applyDelta(d: CharacterDelta): void;
}
