export declare class DeputyState {
    entityId: number;
    posX: number;
    posY: number;
    revision: number;
    hp: number;
    life: number;
    static encode(m: DeputyState): Uint8Array;
    static decode(b: Uint8Array): DeputyState;
}
export declare class DeputyDelta {
    entityId: number;
    posX?: number;
    posY?: number;
    revision: number;
    hp?: number;
    life?: number;
    static encode(m: DeputyDelta): Uint8Array;
    static decode(b: Uint8Array): DeputyDelta;
}
export declare class OutlawState {
    entityId: number;
    posX: number;
    posY: number;
    revision: number;
    hp: number;
    life: number;
    static encode(m: OutlawState): Uint8Array;
    static decode(b: Uint8Array): OutlawState;
}
export declare class OutlawDelta {
    entityId: number;
    posX?: number;
    posY?: number;
    revision: number;
    hp?: number;
    life?: number;
    static encode(m: OutlawDelta): Uint8Array;
    static decode(b: Uint8Array): OutlawDelta;
}
export declare class PlayerState {
    entityId: number;
    posX: number;
    posY: number;
    revision: number;
    hp: number;
    self: boolean;
    life: number;
    static encode(m: PlayerState): Uint8Array;
    static decode(b: Uint8Array): PlayerState;
}
export declare class PlayerDelta {
    entityId: number;
    posX?: number;
    posY?: number;
    revision: number;
    hp?: number;
    self?: boolean;
    life?: number;
    static encode(m: PlayerDelta): Uint8Array;
    static decode(b: Uint8Array): PlayerDelta;
}
export declare class EntityRemoved {
    entityId: number;
    revision: number;
    static encode(m: EntityRemoved): Uint8Array;
    static decode(b: Uint8Array): EntityRemoved;
}
export declare class EntityUpdate {
    deputyState?: DeputyState;
    deputyDelta?: DeputyDelta;
    outlawState?: OutlawState;
    outlawDelta?: OutlawDelta;
    playerState?: PlayerState;
    playerDelta?: PlayerDelta;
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
