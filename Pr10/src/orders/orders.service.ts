import { Injectable, NotFoundException, BadRequestException } from '@nestjs/common';
import { EventsGateway } from '../notifications/events.gateway';
import { MailService } from '../mail/mail.service';

export interface Order {
  id: string;
  product: string;
  price: number;
  status: string;
}

const ALLOWED_STATUSES = [
  'NEW',
  'PAID',
  'SHIPPED',
  'DELIVERED',
  'WARRANTY_ACTIVATED',
  'CANCELLED',
];

@Injectable()
export class OrdersService {
  // Замовлення зберігаємо в пам'яті (БД для цієї роботи не потрібна)
  private orders: Order[] = [
    { id: '101', product: 'Смартфон Samsung Galaxy S24', price: 32999, status: 'NEW' },
    { id: '102', product: 'Ноутбук Lenovo IdeaPad 5', price: 28500, status: 'PAID' },
    { id: '103', product: 'Навушники Sony WH-1000XM5', price: 12499, status: 'NEW' },
  ];

  constructor(
    private readonly eventsGateway: EventsGateway,
    private readonly mailService: MailService,
  ) {}

  findAll() {
    return this.orders;
  }

  findOne(id: string) {
    const order = this.orders.find((o) => o.id === id);
    if (!order) {
      throw new NotFoundException(`Замовлення ${id} не знайдено`);
    }
    return order;
  }

  async updateStatus(id: string, status: string, customerEmail: string) {
    if (!status || !ALLOWED_STATUSES.includes(status)) {
      throw new BadRequestException(
        `Невірний статус. Дозволені: ${ALLOWED_STATUSES.join(', ')}`,
      );
    }
    if (!customerEmail || !customerEmail.includes('@')) {
      throw new BadRequestException('Невірний email покупця');
    }

    const order = this.findOne(id);
    order.status = status;

    // 1) WebSocket-сповіщення в кімнату замовлення
    this.eventsGateway.emitToRoom(`order_${id}`, 'orderStatusChanged', {
      orderId: id,
      status,
      product: order.product,
      time: new Date().toISOString(),
    });

    // 2) Лист покупцю
    const html = this.mailService.buildOrderStatusEmail(
      id,
      status,
      order.product,
      order.price,
    );
    await this.mailService.sendNotificationEmail(
      customerEmail,
      `Замовлення №${id}: зміна статусу`,
      html,
    );

    return {
      success: true,
      message: 'Статус замовлення оновлено, сповіщення надіслано в кімнату та на пошту',
    };
  }
}
