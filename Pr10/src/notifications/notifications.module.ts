import { Module } from '@nestjs/common';
import { EventsGateway } from './events.gateway';
import { NotificationsController } from './notifications.controller';

@Module({
  controllers: [NotificationsController],
  providers: [EventsGateway],
  exports: [EventsGateway],
})
export class NotificationsModule {}
