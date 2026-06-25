// Package ports 定义系统所有出站端口（接口）。
//
// 本包只包含接口与值对象，不包含任何实现。
// 上层（usecase / core）依赖此处接口，下层（adapters）实现此处接口，
// 从而实现依赖倒置（DIP），保持核心稳定、外围可替换。
package ports
