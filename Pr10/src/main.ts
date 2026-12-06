import { NestFactory } from '@nestjs/core';
import { NestExpressApplication } from '@nestjs/platform-express';
import { join } from 'path';
import { AppModule } from './app.module';

async function bootstrap() {
  const app = await NestFactory.create<NestExpressApplication>(AppModule);

  // Віддаємо client.html з папки public: http://localhost:3000/client.html
  app.useStaticAssets(join(__dirname, '..', 'public'));

  // Дозволяємо запити з будь-яких джерел (для тестування)
  app.enableCors();

  await app.listen(3000);
  console.log('Сервер запущено: http://localhost:3000');
  console.log('Клієнт: http://localhost:3000/client.html');
}
bootstrap();
