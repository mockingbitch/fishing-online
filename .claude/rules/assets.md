---
paths:
  - "assets/**"
  - "tools/assets/**"
---

# Quy tắc cho asset 3D

## Bố cục
- `assets/manifest.yaml`: danh sách asset và là nguồn sự thật. Mỗi asset có `id`, `type`, mô tả hoặc ảnh mẫu, kích thước thật theo mét, ngân sách, nguồn gốc, điều khoản sử dụng và `status`.
- `assets/<loại>/<id>/`: file `.glb` đã tối ưu và các mức LOD. Loại theo PLAN.md mục 13: `environments`, `fish`, `equipment`, `characters`.
- `assets/_work/`: file thô và file trung gian. Không đưa vào git và không được game tải.
- `assets/_review/`: ảnh xem trước và trang duyệt.
- `tools/assets/`: script của quy trình.

## Trạng thái
`draft` → `generated` → `checked` → `approved` hoặc `rejected`.

Chỉ người duyệt chuyển sang `approved`. Game chỉ được tải asset `approved`.

## Ngân sách mặc định
Các con số dưới đây là giả định, cần chốt lại sau lát cắt đồ họa của Phase 1.

| Loại | Tam giác LOD0 | Texture | Dung lượng file |
|---|---|---|---|
| Đồ vật nhỏ | 3.000 | 1024 | 500 KB |
| Đồ vật lớn, cụm môi trường | 10.000 | 2048 | 1,5 MB |
| Cá | 8.000 | 2048 | 1,5 MB |

- Mỗi asset có ít nhất hai mức LOD ngoài LOD0, trừ đồ vật nhỏ.
- Tổng asset tải lúc khởi động không vượt mục tiêu ở PLAN.md mục 11.1.

## Quy ước kỹ thuật
- Định dạng glTF nhị phân (`.glb`), vật liệu PBR metallic-roughness.
- Đơn vị mét, trục Y hướng lên, gốc tọa độ ở đáy và giữa vật.
- Texture nén KTX2; lưới nén Meshopt hoặc Draco.
- Tên file và `id` dùng kebab-case tiếng Anh.
- Cá không cần rig xương; chuyển động bơi do shader đảm nhiệm, nên thân cá phải nằm dọc một trục và có đủ đỉnh dọc thân.
- Texture không được chứa bóng đổ hay vùng sáng vẽ sẵn.

## An toàn và bản quyền
- API key chỉ nằm trong biến môi trường.
- Mỗi asset ghi rõ dịch vụ sinh, ngày sinh và điều khoản sử dụng. Asset không rõ quyền dùng thương mại không được `approved`.
- Asset tải từ thư viện ngoài ghi rõ nguồn và giấy phép.

Mọi asset đi qua `/asset-gen`. Không chép tay file vào thư mục asset của game.
