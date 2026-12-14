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
export declare class ServerEvent {
    impact?: ImpactEvent;
    notice?: NoticeEvent;
    static decode(b: Uint8Array): ServerEvent;
}
