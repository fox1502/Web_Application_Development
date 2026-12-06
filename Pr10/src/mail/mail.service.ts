import { Injectable, Logger } from '@nestjs/common';
import * as nodemailer from 'nodemailer';

@Injectable()
export class MailService {
  private readonly logger = new Logger(MailService.name);

  // Підключення до локального SMTP (Mailpit)
  private transporter = nodemailer.createTransport({
    host: 'localhost',
    port: 1025,
    ignoreTLS: true,
  });

  // Універсальний метод відправки листа
  async sendNotificationEmail(to: string, subject: string, htmlContent: string) {
    const info = await this.transporter.sendMail({
      from: '"GadgetShop" <no-reply@gadgetshop.local>',
      to,
      subject,
      html: htmlContent,
    });
    this.logger.log(
      `Лист успішно надіслано на адресу ${to} (Message ID: ${info.messageId})`,
    );
    return info;
  }

  // HTML-шаблон листа про зміну статусу замовлення гаджета
  buildOrderStatusEmail(orderId: string, status: string, product: string, price: number) {
    const statusText = this.translateStatus(status);

    return `
<!DOCTYPE html>
<html lang="uk">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Статус замовлення</title>
</head>
<body style="margin:0;padding:0;background:#f2f4f8;font-family:Arial,Helvetica,sans-serif;">
  <table width="100%" cellpadding="0" cellspacing="0" style="background:#f2f4f8;padding:20px 0;">
    <tr>
      <td align="center">
        <table width="100%" cellpadding="0" cellspacing="0" style="max-width:600px;background:#ffffff;border-radius:8px;overflow:hidden;">
          <tr>
            <td style="background:#1a73e8;color:#ffffff;padding:24px;text-align:center;">
              <div style="font-size:26px;font-weight:bold;">&#9889; GadgetShop</div>
              <div style="font-size:14px;margin-top:4px;">Гаджети та електроніка</div>
            </td>
          </tr>
          <tr>
            <td style="padding:24px;color:#333333;">
              <h2 style="margin:0 0 12px 0;">Статус вашого замовлення змінено</h2>
              <p style="margin:0 0 16px 0;line-height:1.5;">
                Дякуємо за покупку! Новий статус замовлення
                <b>№${orderId}</b>: <span style="color:#1a73e8;font-weight:bold;">${statusText}</span>.
              </p>
              <table width="100%" cellpadding="8" cellspacing="0" style="border-collapse:collapse;">
                <tr style="background:#f2f4f8;">
                  <td style="border:1px solid #dddddd;"><b>Номер замовлення</b></td>
                  <td style="border:1px solid #dddddd;">${orderId}</td>
                </tr>
                <tr>
                  <td style="border:1px solid #dddddd;"><b>Товар</b></td>
                  <td style="border:1px solid #dddddd;">${product}</td>
                </tr>
                <tr style="background:#f2f4f8;">
                  <td style="border:1px solid #dddddd;"><b>Сума</b></td>
                  <td style="border:1px solid #dddddd;">${price} грн</td>
                </tr>
                <tr>
                  <td style="border:1px solid #dddddd;"><b>Статус / гарантія</b></td>
                  <td style="border:1px solid #dddddd;">${statusText}</td>
                </tr>
              </table>
              <p style="text-align:center;margin:28px 0 8px 0;">
                <a href="http://localhost:3000/client.html"
                   style="background:#1a73e8;color:#ffffff;text-decoration:none;padding:12px 28px;border-radius:6px;display:inline-block;">
                  Переглянути замовлення
                </a>
              </p>
            </td>
          </tr>
          <tr>
            <td style="background:#f2f4f8;color:#888888;font-size:12px;text-align:center;padding:16px;">
              Це автоматичний лист, не відповідайте на нього.<br>
              &copy; 2026 GadgetShop
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`;
  }

  private translateStatus(status: string): string {
    const map: Record<string, string> = {
      NEW: 'Нове замовлення',
      PAID: 'Оплачено',
      SHIPPED: 'Відправлено',
      DELIVERED: 'Доставлено',
      WARRANTY_ACTIVATED: 'Гарантію активовано',
      CANCELLED: 'Скасовано',
    };
    return map[status] || status;
  }
}
