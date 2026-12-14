export declare class CharacterState {
    entityId: number;
    posX: number;
    posY: number;
    revision: number;
    kind: number;
    hp: number;
    self: boolean;
    life: number;
    static encode(m: CharacterState): Uint8Array;
    static decode(b: Uint8Array): CharacterState;
}
export declare class CharacterDelta {
    entityId: number;
    posX?: number;
    posY?: number;
    revision: number;
    kind?: number;
    hp?: number;
    self?: boolean;
    life?: number;
    static encode(m: CharacterDelta): Uint8Array;
    static decode(b: Uint8Array): CharacterDelta;
}
export declare class ProjectileState {
    entityId: number;
    posX: number;
    posY: number;
    revision: number;
    source: number;
    vx: number;
    vy: number;
    static encode(m: ProjectileState): Uint8Array;
    static decode(b: Uint8Array): ProjectileState;
}
export declare class ProjectileDelta {
    entityId: number;
    posX?: number;
    posY?: number;
    revision: number;
    source?: number;
    vx?: number;
    vy?: number;
    static encode(m: ProjectileDelta): Uint8Array;
    static decode(b: Uint8Array): ProjectileDelta;
}
export declare class EntityRemoved {
    entityId: number;
    revision: number;
    static encode(m: EntityRemoved): Uint8Array;
    static decode(b: Uint8Array): EntityRemoved;
}
export declare class EntityUpdate {
    characterState?: CharacterState;
    characterDelta?: CharacterDelta;
    projectileState?: ProjectileState;
    projectileDelta?: ProjectileDelta;
    entityRemoved?: EntityRemoved;
    static decode(b: Uint8Array): EntityUpdate;
}
export declare class InputCommand {
    entityId: number;
    action: number;
    dx: number;
    dy: number;
    life: number;
    seq: number;
    static encode(m: InputCommand): Uint8Array;
}
export declare class ClientMessage {
    input?: InputCommand;
    static encode(m: ClientMessage): Uint8Array;
}
export declare class ClientPacket {
    static encode(frames: Uint8Array[]): Uint8Array;
}
