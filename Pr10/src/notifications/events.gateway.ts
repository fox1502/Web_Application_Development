import {
  WebSocketGateway,
  WebSocketServer,
  SubscribeMessage,
  OnGatewayConnection,
  OnGatewayDisconnect,
  MessageBody,
  ConnectedSocket,
} from '@nestjs/websockets';
import { Logger } from '@nestjs/common';
import { Server, Socket } from 'socket.io';

@WebSocketGateway({ cors: { origin: '*' } })
export class EventsGateway implements OnGatewayConnection, OnGatewayDisconnect {
  @WebSocketServer()
  server: Server;

  private readonly logger = new Logger(EventsGateway.name);

  // Клієнт підключився
  handleConnection(client: Socket) {
    this.logger.log(`Клієнт підключився: ${client.id}`);
  }

  // Клієнт відключився (закрив вкладку або втратив зв'язок)
  handleDisconnect(client: Socket) {
    this.logger.log(`Клієнт відключився: ${client.id}`);
  }

  // ===== Рівень 1 =====

  // Клієнт шле ping - у відповідь отримує pong з таймстемпом
  @SubscribeMessage('ping')
  handlePing(@MessageBody() data: string, @ConnectedSocket() client: Socket) {
    client.emit('pong', {
      message: data,
      timestamp: new Date().toISOString(),
    });
  }

  // Широкомовне повідомлення всім підключеним клієнтам
  @SubscribeMessage('broadcastNotification')
  handleBroadcast(@MessageBody() data: string, @ConnectedSocket() client: Socket) {
    this.server.emit('globalAlert', { sender: client.id, message: data });
  }

  // ===== Рівень 2 =====

  // Приєднання до кімнати (наприклад, order_101)
  @SubscribeMessage('joinRoom')
  handleJoinRoom(
    @MessageBody('roomId') roomId: string,
    @ConnectedSocket() client: Socket,
  ) {
    if (!roomId) {
      client.emit('joined', { status: 'error', message: 'Не вказано назву кімнати' });
      return;
    }
    client.join(roomId);
    this.logger.log(`Клієнт ${client.id} приєднався до кімнати: ${roomId}`);
    client.emit('joined', { status: 'success', roomId });
  }

  // Вихід з кімнати
  @SubscribeMessage('leaveRoom')
  handleLeaveRoom(
    @MessageBody('roomId') roomId: string,
    @ConnectedSocket() client: Socket,
  ) {
    if (!roomId) {
      client.emit('left', { status: 'error', message: 'Не вказано назву кімнати' });
      return;
    }
    client.leave(roomId);
    this.logger.log(`Клієнт ${client.id} вийшов з кімнати: ${roomId}`);
    client.emit('left', { status: 'success', roomId });
  }

  // Відправка події тільки тим, хто в кімнаті
  emitToRoom(roomId: string, event: string, data: any) {
    this.server.to(roomId).emit(event, data);
    this.logger.log(
      `Сповіщення надіслано в кімнату ${roomId}: ${JSON.stringify({ event, ...data })}`,
    );
  }

  // Кількість активних підключень (для SSE)
  getClientsCount(): number {
    return this.server.engine.clientsCount;
  }
}
