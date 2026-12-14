/** Client-side synced state for a Character entity. */
export class SyncedCharacter {
    constructor(entityId) {
        this._posX = 0;
        this._posY = 0;
        this._revision = 0;
        this._kind = 0;
        this._hp = 0;
        this._self = false;
        this._life = 0;
        this.entityId = entityId;
    }
    get posX() {
        return this._posX;
    }
    get posY() {
        return this._posY;
    }
    get revision() {
        return this._revision;
    }
    get kind() {
        return this._kind;
    }
    get hp() {
        return this._hp;
    }
    get self() {
        return this._self;
    }
    get life() {
        return this._life;
    }
    /** Applies a full state snapshot (used on join / world state). */
    applyState(s) {
        this._posX = s.posX;
        this._posY = s.posY;
        this._revision = Number(s.revision);
        this._kind = s.kind;
        this._hp = s.hp;
        this._self = s.self;
        this._life = s.life;
    }
    /** Applies a delta update (only present fields are overwritten). */
    applyDelta(d) {
        this._revision = Number(d.revision);
        if (d.posX !== undefined)
            this._posX = d.posX;
        if (d.posY !== undefined)
            this._posY = d.posY;
        if (d.kind !== undefined)
            this._kind = d.kind;
        if (d.hp !== undefined)
            this._hp = d.hp;
        if (d.self !== undefined)
            this._self = d.self;
        if (d.life !== undefined)
            this._life = d.life;
    }
}
