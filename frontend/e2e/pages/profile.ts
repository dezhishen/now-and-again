/**
 * Profile page (`/profile`) — personal info, password, channels and global notification defaults.
 */
import { expect, type Page, type Locator } from '@playwright/test';
import { BasePage } from './base';

export class ProfilePage extends BasePage {
  readonly heading: Locator;
  readonly notificationManager: Locator;
  readonly notificationSettingEditor: Locator;
  readonly addChannelButton: Locator;
  readonly channelModal: Locator;
  readonly pluginSelect: Locator;
  readonly channelNameInput: Locator;
  readonly channelSaveButton: Locator;
  readonly settingEnabledCheckbox: Locator;
  readonly quietEnabledCheckbox: Locator;
  readonly quietStartInput: Locator;
  readonly quietEndInput: Locator;
  readonly quietTimezoneInput: Locator;
  readonly saveSettingButton: Locator;
  readonly confirmOkButton: Locator;

  constructor(public page: Page) {
    super(page);
    this.heading = page.getByRole('heading', { name: '个人中心' });
    this.notificationManager = page.locator('[data-testid="notification-channel-manager"]');
    this.notificationSettingEditor = page.locator('[data-testid="notification-setting-editor"]');
    this.addChannelButton = page.locator('[data-testid="notification-channel-add"]');
    this.channelModal = page.locator('[data-testid="notification-channel-modal"]');
    this.pluginSelect = page.locator('[data-testid="notification-channel-plugin"]');
    this.channelNameInput = page.locator('[data-testid="notification-channel-name"]');
    this.channelSaveButton = page.locator('[data-testid="notification-channel-save"]');
    this.settingEnabledCheckbox = page.locator('[data-testid="notification-setting-enabled"]');
    this.quietEnabledCheckbox = page.locator('[data-testid="notification-setting-quiet-enabled"]');
    this.quietStartInput = page.locator('[data-testid="notification-setting-quiet-start"]');
    this.quietEndInput = page.locator('[data-testid="notification-setting-quiet-end"]');
    this.quietTimezoneInput = page.locator('[data-testid="notification-setting-quiet-timezone"]');
    this.saveSettingButton = page.locator('[data-testid="notification-setting-save"]');
    this.confirmOkButton = page.locator('.modal-overlay .btn-danger').last();
  }

  async goto(): Promise<void> {
    await this.page.goto('/profile');
    await this.heading.waitFor({ state: 'visible', timeout: 15000 });
    await this.notificationManager.waitFor({ state: 'visible', timeout: 15000 });
    await this.notificationSettingEditor.waitFor({ state: 'visible', timeout: 15000 });
  }

  channelItem(name: string): Locator {
    return this.page.locator('[data-testid="notification-channel-item"]').filter({ hasText: name });
  }

  channelSettingLabel(channelId: string): Locator {
    return this.page.locator(`[data-testid="notification-setting-channel-${channelId}"]`);
  }

  configInput(key: string): Locator {
    return this.page.locator(`[data-testid="notification-config-${key}"]`);
  }

  eventSettingsSection(moduleId: string): Locator {
    return this.page.locator(`[data-testid="notification-event-settings-${moduleId}"]`);
  }

  eventCheckbox(moduleId: string, event: string): Locator {
    return this.eventSettingsSection(moduleId).locator(`[data-testid="notification-setting-event-${event}"]`);
  }

  eventChannelCheckbox(moduleId: string, event: string, channelId: string): Locator {
    return this.eventSettingsSection(moduleId).locator(`[data-testid="notification-event-channel-${event}-${channelId}"]`);
  }

  eventQuietOverrideCheckbox(moduleId: string, event: string): Locator {
    return this.eventSettingsSection(moduleId).locator(`[data-testid="notification-event-quiet-override-${event}"]`);
  }

  eventQuietEnabledCheckbox(moduleId: string, event: string): Locator {
    return this.eventSettingsSection(moduleId).locator(`[data-testid="notification-event-quiet-enabled-${event}"]`);
  }

  eventQuietStartInput(moduleId: string, event: string): Locator {
    return this.eventSettingsSection(moduleId).locator(`[data-testid="notification-event-quiet-start-${event}"]`);
  }

  eventQuietEndInput(moduleId: string, event: string): Locator {
    return this.eventSettingsSection(moduleId).locator(`[data-testid="notification-event-quiet-end-${event}"]`);
  }

  eventQuietTimezoneInput(moduleId: string, event: string): Locator {
    return this.eventSettingsSection(moduleId).locator(`[data-testid="notification-event-quiet-timezone-${event}"]`);
  }

  eventOption(moduleId: string, event: string, key: string): Locator {
    return this.eventSettingsSection(moduleId).locator(`[data-testid="notification-event-option-${event}-${key}"]`);
  }

  eventSaveButton(moduleId: string): Locator {
    return this.page.locator(`[data-testid="notification-event-settings-save-${moduleId}"]`);
  }

  eventSettingsModal(moduleId: string): Locator {
    return this.page.locator(`[data-testid="notification-settings-modal-${moduleId}"]`);
  }

  async openEventSettings(moduleId: string): Promise<void> {
    await this.page.locator(`[data-testid="notification-settings-btn-${moduleId}"]`).click();
    await expect(this.eventSettingsModal(moduleId)).toBeVisible();
  }

  async closeEventSettings(moduleId: string): Promise<void> {
    await this.page.locator(`[data-testid="notification-settings-close-${moduleId}"]`).click();
    await expect(this.eventSettingsModal(moduleId)).toBeHidden();
  }

  async createEmailChannel(name: string, smtpHost: string = 'smtp.example.com'): Promise<void> {
    await this.addChannelButton.click();
    await expect(this.channelModal).toBeVisible();
    await this.pluginSelect.selectOption('email');
    await this.channelNameInput.fill(name);
    await this.configInput('smtp_host').fill(smtpHost);
    await this.configInput('smtp_port').fill('2525');
    await this.configInput('from').fill('e2e@example.com');
    await this.configInput('to').fill('notify@example.com');
    await this.channelSaveButton.click();
    await expect(this.channelModal).toBeHidden({ timeout: 10000 });
  }

  async renameChannel(oldName: string, newName: string): Promise<void> {
    const item = this.channelItem(oldName);
    await item.locator('[data-testid="notification-channel-edit"]').click();
    await expect(this.channelModal).toBeVisible();
    await this.channelNameInput.fill(newName);
    await this.channelSaveButton.click();
    await expect(this.channelModal).toBeHidden({ timeout: 10000 });
  }

  async deleteChannel(name: string): Promise<void> {
    const item = this.channelItem(name);
    await item.locator('[data-testid="notification-channel-delete"]').click();
    await expect(this.confirmOkButton).toBeVisible();
    await this.confirmOkButton.click();
    await expect(item).toHaveCount(0, { timeout: 10000 });
  }

  async savePersonalSetting(options: {
    channelId: string;
    start: string;
    end: string;
    timezone: string;
  }): Promise<void> {
    const channelLabel = this.channelSettingLabel(options.channelId);
    await expect(channelLabel).toBeVisible({ timeout: 10000 });
    await this.settingEnabledCheckbox.check();
    await channelLabel.locator('input[type="checkbox"]').check();
    await this.quietEnabledCheckbox.check();
    await this.quietStartInput.fill(options.start);
    await this.quietEndInput.fill(options.end);
    await this.quietTimezoneInput.fill(options.timezone);
    await this.saveSettingButton.click();
  }
}
