package usecase

import (
	"fmt"
	"strings"

	"singgah-pos-backend/internal/domain/entity"
	domainErrors "singgah-pos-backend/internal/domain/errors"
	"singgah-pos-backend/internal/repository"
	"singgah-pos-backend/internal/repository/postgres"

	"gorm.io/gorm"
)

type ProductUsecase struct {
	productRepo    repository.ProductRepository
	ingredientRepo repository.IngredientRepository
	settingRepo    repository.SettingRepository
}

func NewProductUsecase(db *gorm.DB) *ProductUsecase {
	return &ProductUsecase{
		productRepo:    postgres.NewProductRepository(db),
		ingredientRepo: postgres.NewIngredientRepository(db),
		settingRepo:    postgres.NewSettingRepository(db),
	}
}

type CreateProductRequest struct {
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Price       float64 `json:"price"`
	Stock       int     `json:"stock"`
	Sku         string  `json:"sku"`
	Description string  `json:"description"`
	ImageURL    string  `json:"image_url"`
	Recipe      []struct {
		IngredientID uint    `json:"ingredient_id"`
		Quantity     float64 `json:"quantity"`
	} `json:"recipe"`
}

func (uc *ProductUsecase) GetAll(limit, offset int) ([]entity.ProductResponse, error) {
	products, err := uc.productRepo.FindAll(limit, offset)
	if err != nil {
		return nil, err
	}
	resp := make([]entity.ProductResponse, len(products))
	for i, p := range products {
		resp[i] = p.ToResponse()
	}
	return resp, nil
}

func (uc *ProductUsecase) GetByID(id uint) (*entity.ProductResponse, error) {
	product, err := uc.productRepo.FindByIDWithRecipe(id)
	if err != nil {
		return nil, domainErrors.NewNotFoundError("product")
	}
	resp := product.ToResponse()
	return &resp, nil
}

func (uc *ProductUsecase) Create(req CreateProductRequest) (*entity.ProductResponse, error) {
	var totalCost float64
	recipeItems := make([]entity.RecipeItem, 0, len(req.Recipe))

	for _, item := range req.Recipe {
		ingredient, err := uc.ingredientRepo.FindByID(item.IngredientID)
		if err != nil {
			return nil, domainErrors.NewInvalidInputError(fmt.Sprintf("bahan ID %d tidak ditemukan", item.IngredientID))
		}
		cost := item.Quantity * ingredient.CostPerUnit
		totalCost += cost
		recipeItems = append(recipeItems, entity.RecipeItem{
			IngredientID: item.IngredientID,
			Quantity:     item.Quantity,
		})
	}

	product := &entity.Product{
		Name:        req.Name,
		Category:    req.Category,
		Price:       req.Price,
		Cost:        totalCost,
		Stock:       req.Stock,
		Sku:         req.Sku,
		Description: req.Description,
		ImageURL:    req.ImageURL,
	}

	if err := uc.productRepo.Create(product); err != nil {
		return nil, err
	}

	if len(recipeItems) > 0 {
		for i := range recipeItems {
			recipeItems[i].ProductID = product.ID
		}
		if err := uc.productRepo.CreateRecipeItems(recipeItems); err != nil {
			return nil, err
		}
	}

	created, err := uc.productRepo.FindByIDWithRecipe(product.ID)
	if err != nil {
		return nil, err
	}
	resp := created.ToResponse()
	return &resp, nil
}

func (uc *ProductUsecase) Update(id uint, req CreateProductRequest) (*entity.ProductResponse, error) {
	existing, err := uc.productRepo.FindByID(id)
	if err != nil {
		return nil, domainErrors.NewNotFoundError("product")
	}

	var totalCost float64
	recipeItems := make([]entity.RecipeItem, 0, len(req.Recipe))

	for _, item := range req.Recipe {
		ingredient, err := uc.ingredientRepo.FindByID(item.IngredientID)
		if err != nil {
			return nil, domainErrors.NewInvalidInputError(fmt.Sprintf("bahan ID %d tidak ditemukan", item.IngredientID))
		}
		cost := item.Quantity * ingredient.CostPerUnit
		totalCost += cost
		recipeItems = append(recipeItems, entity.RecipeItem{
			ProductID:    existing.ID,
			IngredientID: item.IngredientID,
			Quantity:     item.Quantity,
		})
	}

	existing.Name = req.Name
	existing.Category = req.Category
	existing.Price = req.Price
	existing.Cost = totalCost
	existing.Stock = req.Stock
	existing.Sku = req.Sku
	existing.Description = req.Description
	existing.ImageURL = req.ImageURL

	if err := uc.productRepo.DeleteRecipeByProductID(id); err != nil {
		return nil, err
	}

	if err := uc.productRepo.Update(existing); err != nil {
		return nil, err
	}

	if len(recipeItems) > 0 {
		if err := uc.productRepo.CreateRecipeItems(recipeItems); err != nil {
			return nil, err
		}
	}

	updated, err := uc.productRepo.FindByIDWithRecipe(id)
	if err != nil {
		return nil, err
	}
	resp := updated.ToResponse()
	return &resp, nil
}

func (uc *ProductUsecase) Delete(id uint) error {
	return uc.productRepo.Delete(id)
}

// PublicProductItem represents sanitised product info for public mobile ordering (no HPP / recipe leaks)
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type PublicProductItem struct {
	ID          uint    `json:"id"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Price       float64 `json:"price"`
	Stock       int     `json:"stock"`
	Description string  `json:"description"`
	ImageURL    string  `json:"image_url"`
	Available   bool    `json:"available"`
}

type PublicMenuResponse struct {
	StoreName        string              `json:"store_name"`
	OutletName       string              `json:"outlet_name"`
	LogoURL          string              `json:"logo_url"`
	SelfOrderEnabled bool                `json:"self_order_enabled"`
	Categories       []string            `json:"categories"`
	Products         []PublicProductItem `json:"products"`
	Items            []PublicProductItem `json:"items"`
}

// GetPublicMenu returns public-facing menu catalog for smartphone self-ordering
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (uc *ProductUsecase) GetPublicMenu(outletID ...uint) (*PublicMenuResponse, error) {
	products, err := uc.productRepo.FindAll(300, 0)
	if err != nil {
		return nil, err
	}

	selfOrderEnabled := true
	logoURL := ""
	storeName := "Singgah Coffee"
	if uc.settingRepo != nil {
		if setting, err := uc.settingRepo.FindByKey("self_order_enabled"); err == nil {
			if strings.ToLower(strings.TrimSpace(setting.Value)) == "false" {
				selfOrderEnabled = false
			}
		}
		if setting, err := uc.settingRepo.FindByKey("outlet_logo_url"); err == nil {
			logoURL = strings.TrimSpace(setting.Value)
		}
		if setting, err := uc.settingRepo.FindByKey("outlet_name"); err == nil {
			if val := strings.TrimSpace(setting.Value); val != "" {
				storeName = val
			}
		}
	}

	categoryMap := make(map[string]bool)
	var categoryOrder []string
	var publicProducts []PublicProductItem

	// Cache stok bahan untuk pengecekan ketersediaan produk ber-resep.
	// BUG-014: menu self-order harus memakai stok KEDAI (bar), bukan
	// kedai+gudang. Stok gudang belum bisa diracik barista, sehingga
	// menampilkannya sebagai "tersedia" membuat pesanan gagal saat dibuat
	// (order creation memvalidasi KedaiStock).
	ingredientStock := make(map[uint]float64)
	if uc.ingredientRepo != nil {
		if ings, err := uc.ingredientRepo.FindAll(); err == nil {
			for _, ing := range ings {
				ingredientStock[ing.ID] = ing.KedaiStock
			}
		}
	}

	for _, p := range products {
		cat := strings.TrimSpace(p.Category)
		if cat == "" {
			cat = "Lainnya"
		}
		if !categoryMap[cat] {
			categoryMap[cat] = true
			categoryOrder = append(categoryOrder, cat)
		}

		// Availability logic:
		// 1. Minuman & produk racikan barista: SELALU Available (diracik on demand)
		// 2. Produk dengan resep: Available
		// 3. Hanya produk fisik kemasan/retail non-minuman dengan stock <= 0 yang out of stock
		isAvailable := true
		lowerCat := strings.ToLower(cat)
		isBeverage := strings.Contains(lowerCat, "kopi") ||
			strings.Contains(lowerCat, "tea") ||
			strings.Contains(lowerCat, "air") ||
			strings.Contains(lowerCat, "non kopi") ||
			strings.Contains(lowerCat, "minum") ||
			strings.Contains(lowerCat, "gula")

		if !isBeverage && len(p.Recipe) == 0 && p.Stock <= 0 {
			if lowerCat == "makanan" || lowerCat == "snack" || lowerCat == "retail" {
				isAvailable = false
			}
		}

		// Produk ber-resep: tersedia hanya jika semua bahan cukup.
		if len(p.Recipe) > 0 {
			for _, r := range p.Recipe {
				if ingredientStock[r.IngredientID] < r.Quantity {
					isAvailable = false
					break
				}
			}
		}
		publicProducts = append(publicProducts, PublicProductItem{
			ID:          p.ID,
			Name:        p.Name,
			Category:    cat,
			Price:       p.Price,
			Stock:       p.Stock,
			Description: p.Description,
			ImageURL:    p.ImageURL,
			Available:   isAvailable,
		})
	}

	return &PublicMenuResponse{
		StoreName:        storeName,
		OutletName:       storeName,
		LogoURL:          logoURL,
		SelfOrderEnabled: selfOrderEnabled,
		Categories:       categoryOrder,
		Products:         publicProducts,
		Items:            publicProducts,
	}, nil
}

// Recipe import/export helpers (CSV template)
type RecipeImportRow struct {
	ProductID      uint    `json:"product_id"`
	ProductName    string  `json:"product_name"`
	IngredientID   uint    `json:"ingredient_id"`
	IngredientName string  `json:"ingredient_name"`
	Quantity       float64 `json:"quantity"`
	Unit           string  `json:"unit"`
}

type RecipeImportPreview struct {
	Valid   []RecipeImportRow `json:"valid"`
	Invalid []string          `json:"invalid"`
}

func (uc *ProductUsecase) GetRecipeTemplate() ([]entity.Product, error) {
	products, err := uc.productRepo.FindAll(1000, 0)
	if err != nil {
		return nil, err
	}
	res := make([]entity.Product, 0, len(products))
	for _, p := range products {
		prod, err := uc.productRepo.FindByIDWithRecipe(p.ID)
		if err != nil {
			continue
		}
		res = append(res, *prod)
	}
	return res, nil
}

func (uc *ProductUsecase) PreviewRecipeImport(rows []RecipeImportRow) (RecipeImportPreview, error) {
	preview := RecipeImportPreview{Valid: []RecipeImportRow{}, Invalid: []string{}}
	for _, r := range rows {
		prod, err := uc.productRepo.FindByID(r.ProductID)
		if err != nil || prod == nil {
			preview.Invalid = append(preview.Invalid, fmt.Sprintf("product_id %d tidak ditemukan", r.ProductID))
			continue
		}
		ing, err := uc.ingredientRepo.FindByID(r.IngredientID)
		if err != nil || ing == nil {
			preview.Invalid = append(preview.Invalid, fmt.Sprintf("ingredient_id %d tidak ditemukan", r.IngredientID))
			continue
		}
		if r.Quantity < 0 {
			preview.Invalid = append(preview.Invalid, fmt.Sprintf("product_id %d qty negatif", r.ProductID))
			continue
		}
		preview.Valid = append(preview.Valid, r)
	}
	return preview, nil
}

func (uc *ProductUsecase) ConfirmRecipeImport(rows []RecipeImportRow) error {
	// group by product
	grouped := map[uint][]entity.RecipeItem{}
	for _, r := range rows {
		grouped[r.ProductID] = append(grouped[r.ProductID], entity.RecipeItem{
			ProductID:    r.ProductID,
			IngredientID: r.IngredientID,
			Quantity:     r.Quantity,
		})
	}
	for pid, items := range grouped {
		if err := uc.productRepo.DeleteRecipeByProductID(pid); err != nil {
			return err
		}
		if len(items) > 0 {
			if err := uc.productRepo.CreateRecipeItems(items); err != nil {
				return err
			}
		}
	}
	return nil
}
