export declare class ImpactEvent {
    amount: number;
    victim: number;
    static encode(m: ImpactEvent): Uint8Array;
    static decode(b: Uint8Array): ImpactEvent;
}
export declare class NoticeEvent {
    message: string;
    static encode(m: NoticeEvent): Uint8Array;
    static decode(b: Uint8Array): NoticeEvent;
}
export declare class ShotLaunchedEvent {
    shotId: number;
    x: number;
    y: number;
    vx: number;
    vy: number;
    maxDuration: number;
    static encode(m: ShotLaunchedEvent): Uint8Array;
    static decode(b: Uint8Array): ShotLaunchedEvent;
}
export declare class ShotStoppedEvent {
    shotId: number;
    x: number;
    y: number;
    static encode(m: ShotStoppedEvent): Uint8Array;
    static decode(b: Uint8Array): ShotStoppedEvent;
}
export declare class ServerEvent {
    impact?: ImpactEvent;
    notice?: NoticeEvent;
    shotLaunched?: ShotLaunchedEvent;
    shotStopped?: ShotStoppedEvent;
    static decode(b: Uint8Array): ServerEvent;
}
