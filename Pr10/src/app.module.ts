import { Module } from '@nestjs/common';
import { NotificationsModule } from './notifications/notifications.module';
import { MailModule } from './mail/mail.module';
import { OrdersModule } from './orders/orders.module';

@Module({
  imports: [NotificationsModule, MailModule, OrdersModule],
})
export class AppModule {}
