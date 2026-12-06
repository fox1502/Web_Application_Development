import { Controller, Sse, MessageEvent } from '@nestjs/common';
import { Observable, interval, map } from 'rxjs';
import { EventsGateway } from './events.gateway';

@Controller('notifications')
export class NotificationsController {
  constructor(private readonly eventsGateway: EventsGateway) {}

  // SSE: GET /notifications/events/stream
  // Кожні 5 секунд відправляє клієнту статус сервера
  @Sse('events/stream')
  streamEvents(): Observable<MessageEvent> {
    return interval(5000).pipe(
      map((tick) => ({
        data: {
          tick,
          status: 'OK',
          activeConnections: this.eventsGateway.getClientsCount(),
          serverTime: new Date().toISOString(),
        },
      })),
    );
  }
}
