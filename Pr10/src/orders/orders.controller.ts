import { Controller, Get, Patch, Post, Param, Body } from '@nestjs/common';
import { OrdersService } from './orders.service';

@Controller('orders')
export class OrdersController {
  constructor(private readonly ordersService: OrdersService) {}

  @Get()
  findAll() {
    return this.ordersService.findAll();
  }

  @Get(':id')
  findOne(@Param('id') id: string) {
    return this.ordersService.findOne(id);
  }

  // PATCH /orders/101/status  (як у прикладі з методички)
  @Patch(':id/status')
  updateStatus(
    @Param('id') id: string,
    @Body() body: { status: string; customerEmail: string },
  ) {
    return this.ordersService.updateStatus(id, body.status, body.customerEmail);
  }

  // POST теж підтримуємо, бо в завданні вказано POST /orders/:id/status
  @Post(':id/status')
  updateStatusPost(
    @Param('id') id: string,
    @Body() body: { status: string; customerEmail: string },
  ) {
    return this.ordersService.updateStatus(id, body.status, body.customerEmail);
  }
}
