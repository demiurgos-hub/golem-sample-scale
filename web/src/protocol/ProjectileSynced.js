/** Client-side synced state for a Projectile entity. */
export class SyncedProjectile {
    constructor(entityId) {
        this._posX = 0;
        this._posY = 0;
        this._revision = 0;
        this._source = 0;
        this._vx = 0;
        this._vy = 0;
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
    get source() {
        return this._source;
    }
    get vx() {
        return this._vx;
    }
    get vy() {
        return this._vy;
    }
    /** Applies a full state snapshot (used on join / world state). */
    applyState(s) {
        this._posX = s.posX;
        this._posY = s.posY;
        this._revision = Number(s.revision);
        this._source = Number(s.source);
        this._vx = s.vx;
        this._vy = s.vy;
    }
    /** Applies a delta update (only present fields are overwritten). */
    applyDelta(d) {
        this._revision = Number(d.revision);
        if (d.posX !== undefined)
            this._posX = d.posX;
        if (d.posY !== undefined)
            this._posY = d.posY;
        if (d.source !== undefined)
            this._source = Number(d.source);
        if (d.vx !== undefined)
            this._vx = d.vx;
        if (d.vy !== undefined)
            this._vy = d.vy;
    }
}
